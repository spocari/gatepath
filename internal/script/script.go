// Package script runs a map's JavaScript on github.com/hajimehoshi/ekuma.
//
// Only the match server runs scripts. One engine drives one World: the
// server calls Tick between BeginStep and Step, and what the script does
// happens in that step. prelude.js makes the `match` object scripts see.
//
// A script can loop for ever or eat memory. Tick stops one that takes too
// long, after which the engine is Dead and the match goes on with the usual
// waves. Ekuma has no limit on memory, so a server that runs maps from
// strangers must cap the match process itself; see docs/DESIGN.md.
package script

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/hajimehoshi/ekuma"

	"gatepath/internal/data"
	"gatepath/internal/sim"
)

//go:embed prelude.js
var prelude string

// Limits on how long a script may run, at the start and in one tick. Going
// over stops it for the rest of the match, which ruins that, so the limit is
// far above what a busy machine could hold a good script up for.
var (
	StartLimit = 2 * time.Second
	TickLimit  = time.Second
)

// ErrDead is returned once a script had to be stopped.
var ErrDead = errors.New("the map script was stopped")

// events are the names scripts know events by.
var events = map[sim.EventKind]string{
	sim.EvDeath: "death", sim.EvLevel: "level", sim.EvQuest: "quest", sim.EvGate: "gate",
	sim.EvExposed: "exposed", sim.EvRespawn: "respawn", sim.EvCast: "cast", sim.EvPoint: "point",
	sim.EvLaid: "pickups", sim.EvTook: "pickup",
}

// Engine runs one map's script.
type Engine struct {
	vm     ekuma.VM
	w      *sim.World
	engine ekuma.Value
	hears  map[sim.EventKind]bool
	dead   bool
	log    func(string)
}

// New runs a map's script up to its top level. log gets what it prints and
// what goes wrong in it.
func New(w *sim.World, name, src string, log func(string)) (*Engine, error) {
	e := &Engine{w: w, log: log, hears: map[sim.EventKind]bool{}}
	// Time and chance come from the match, so a seed settles them too.
	e.vm.SetRandomSource(w.Rand())
	e.vm.SetClock(func() time.Time { return time.Unix(0, 0).Add(time.Duration(w.Clock() * float64(time.Second))) })

	ctx, cancel := context.WithTimeout(context.Background(), StartLimit)
	defer cancel()
	if err := e.vm.Global().Set(ctx, "__host", e.host(ctx)); err != nil {
		return nil, err
	}
	p, err := e.vm.ParseScript(ctx, "prelude.js", prelude)
	if err != nil {
		return nil, err
	}
	if _, err := p.Evaluate(ctx); err != nil {
		return nil, err
	}
	if e.engine, err = e.vm.Global().Get(ctx, "__engine"); err != nil {
		return nil, err
	}
	s, err := e.vm.ParseScript(ctx, name, "\"use strict\";"+src)
	if err != nil {
		return nil, fmt.Errorf("map script: %w", err)
	}
	if _, err := s.Evaluate(ctx); err != nil {
		return nil, fmt.Errorf("map script: %w", err)
	}
	for k, n := range events {
		v, err := e.engine.Call(ctx, "hears", n)
		if err != nil {
			return nil, err
		}
		e.hears[k] = v.Truthy()
	}
	_, err = e.engine.Call(ctx, "start")
	return e, err
}

// Dead reports whether the script was stopped and will do no more.
func (e *Engine) Dead() bool { return e.dead }

// Tick tells the script what happened in the last step and runs the timers
// that are due. events are the World's Events from before BeginStep. Nothing
// happens before the match begins.
func (e *Engine) Tick(events []sim.Event) error {
	if e.dead {
		return ErrDead
	}
	if e.w.Warming() {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), TickLimit)
	defer cancel()
	for i := range events {
		ev := &events[i]
		if !e.hears[ev.Kind] {
			continue
		}
		if err := e.call(ctx, "emit", eventName(ev.Kind), map[string]any{
			"unit": int(ev.Unit), "by": int(ev.Src), "arg": int(ev.Arg), "value": ev.Value,
			"x": ev.Pos.X, "y": ev.Pos.Y, "text": ev.Text}); err != nil {
			return err
		}
	}
	return e.call(ctx, "tick", e.w.Time)
}

func eventName(k sim.EventKind) string { return events[k] }

func (e *Engine) call(ctx context.Context, name string, args ...any) error {
	_, err := e.engine.Call(ctx, name, args...)
	if err == nil {
		return nil
	}
	if ctx.Err() != nil {
		e.dead = true
		return fmt.Errorf("%w: it ran too long", ErrDead)
	}
	var in *ekuma.InternalError
	if errors.As(err, &in) {
		e.dead = true
		return fmt.Errorf("%w: %v", ErrDead, err)
	}
	return err
}

type args []ekuma.Value

func (a args) num(i int) float64 {
	if i < len(a) && a[i].Type() == ekuma.TypeNumber {
		if f := a[i].Float(); !math.IsNaN(f) && !math.IsInf(f, 0) {
			return f
		}
	}
	return 0
}

func (a args) str(i int) string {
	if i < len(a) && a[i].Type() == ekuma.TypeString {
		return a[i].String()
	}
	return ""
}

func (a args) id(i int) uint16 {
	n := a.num(i)
	if n < 0 || n > math.MaxUint16 {
		return 0
	}
	return uint16(n)
}

func (e *Engine) host(ctx context.Context) ekuma.Value {
	w := e.w
	h := e.vm.ValueOf(map[string]any{})
	fn := func(name string, f func(a args) any) {
		_ = h.Set(ctx, name, e.vm.FuncOf(name, func(_ context.Context, _ ekuma.Value, a []ekuma.Value) (any, error) {
			return f(args(a)), nil
		}))
	}
	fn("time", func(args) any { return w.Clock() })
	fn("log", func(a args) any { e.log(a.str(0)); return nil })
	fn("isEvent", func(a args) any {
		for _, n := range events {
			if n == a.str(0) {
				return true
			}
		}
		return false
	})
	fn("lanes", func(args) any {
		var l []any
		for i, x := range w.Map.Lanes {
			l = append(l, map[string]any{"index": i, "name": x.Name})
		}
		return l
	})
	fn("gatepaths", func(args) any {
		l := []any{}
		for i, g := range w.Map.Gatepaths {
			l = append(l, map[string]any{"index": i, "team": g.Team, "lane": g.Lane})
		}
		return l
	})
	fn("points", func(args) any {
		l := []any{}
		for i := range w.Points {
			p := &w.Points[i]
			l = append(l, map[string]any{"index": i, "name": p.Name, "team": p.Team, "x": p.Pos.X, "y": p.Pos.Y, "from": p.From})
		}
		return l
	})
	fn("setPoint", func(a args) any { w.SetPoint(int(a.num(0)), int(a.num(1))); return nil })
	fn("rules", func(args) any {
		var m map[string]any
		b, _ := json.Marshal(w.Data.Rules)
		_ = json.Unmarshal(b, &m)
		return m
	})
	fn("units", func(args) any {
		l := []any{}
		for _, u := range w.Units {
			if u.Alive {
				l = append(l, view(w, u))
			}
		}
		return l
	})
	fn("unit", func(a args) any {
		if u := w.Unit(a.id(0)); u != nil {
			return view(w, u)
		}
		return nil
	})
	fn("wave", func(a args) any { w.SpawnWave(int(a.num(0))); return nil })
	fn("spawn", func(a args) any {
		return int(w.SpawnCreep(a.str(0), int(a.num(1)), int(a.num(2)), int(a.num(3))))
	})
	fn("spawnAt", func(a args) any {
		return int(w.JoinLane(a.str(0), int(a.num(1)), int(a.num(2)), sim.Vec{X: a.num(3), Y: a.num(4)}))
	})
	fn("shell", func(a args) any {
		return w.Shell(int(a.num(0)), sim.Vec{X: a.num(1), Y: a.num(2)}, a.id(3), a.num(4), a.num(5))
	})
	fn("damage", func(a args) any { w.ScriptDamage(a.id(0), a.num(1)); return nil })
	fn("heal", func(a args) any { w.ScriptHeal(a.id(0), a.num(1)); return nil })
	fn("effect", func(a args) any {
		var x data.Effect
		if err := json.Unmarshal([]byte(a.str(1)), &x); err != nil {
			e.log("effect: " + err.Error())
			return nil
		}
		w.ScriptEffect(a.id(0), x)
		return nil
	})
	fn("openGate", func(a args) any { w.OpenGate(int(a.num(0))); return nil })
	fn("announce", func(a args) any {
		s := []rune(a.str(0))
		w.Announce(string(s[:min(len(s), 80)]))
		return nil
	})
	fn("win", func(a args) any { w.Win(int(a.num(0))); return nil })
	return h
}

var kindNames = [...]string{"hero", "creep", "tower", "defender", "core", "turret"}

func view(w *sim.World, u *sim.Unit) map[string]any {
	name := ""
	if u.Kind == sim.Hero {
		name = w.Data.Heroes[u.Type].ID
	} else {
		name = w.Data.Units[u.Type].ID
	}
	return map[string]any{"id": int(u.ID), "kind": kindNames[u.Kind], "type": name, "team": u.Team, "lane": u.Lane,
		"x": u.Pos().X, "y": u.Pos().Y, "level": w.Grid.At(u.Pos()), "alive": u.Alive,
		"health": u.HP, "maxHealth": u.Stats.Health}
}
