// Command android builds the Android app: with ebitenmobile the game as a
// library, then with Gradle the app around it, in mobile/android. Run it from
// the project's folder.
//
//	go run ./tools/android                 a debug build, for one's own phone
//	go run ./tools/android -install        the same, put on the phone at the cable and started
//	go run ./tools/android -bundle         an unsigned release bundle, for a store
//	go run ./tools/android -library        the library only, to go on in Android Studio
//
// It needs the Android SDK with an NDK, and a JDK. Android Studio brings all
// of them, and they are found where it puts them.
package main

import (
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
)

const (
	app      = "mobile/android"
	platform = "android-36" // compileSdk in app/build.gradle
	oldest   = "26"         // minSdk there
)

func main() {
	log.SetFlags(0)
	log.SetPrefix("android: ")
	lobby := flag.String("lobby", os.Getenv("GATEPATH_LOBBY"), "address of the lobby the app is for, such as https://play.example.com; empty to have the app ask (or set GATEPATH_LOBBY)")
	install := flag.Bool("install", false, "put the app on the connected phone and start it")
	bundle := flag.Bool("bundle", false, "make a release bundle (.aab) instead of a debug .apk")
	library := flag.Bool("library", false, "make the library only")
	targets := flag.String("target", "android/arm64,android/arm,android/amd64", "what processors to build for; android/arm64 alone is enough for nearly every phone, and much faster")
	tags := flag.String("tags", "", "build tags; noquic leaves WebTransport out")
	flag.Parse()
	if flag.NArg() > 0 {
		log.Fatalf("unknown argument %q", flag.Arg(0))
	}
	if err := build(*lobby, *targets, *tags, *install, *bundle, *library); err != nil {
		log.Fatal(err)
	}
}

func build(lobby, targets, tags string, install, bundle, library bool) error {
	mod, err := os.ReadFile("go.mod")
	if err != nil || !strings.HasPrefix(string(mod), "module gatepath\n") && !strings.HasPrefix(string(mod), "module gatepath\r\n") {
		return errors.New("run this in the project's folder")
	}
	version, err := ebiten(string(mod))
	if err != nil {
		return err
	}
	sdk, err := findSDK()
	if err != nil {
		return err
	}
	jdk, err := findJDK()
	if err != nil {
		return err
	}
	fmt.Println("Android SDK:", sdk)
	fmt.Println("JDK:        ", jdk)
	env := append(os.Environ(), "ANDROID_HOME="+sdk, "ANDROID_SDK_ROOT="+sdk, "JAVA_HOME="+jdk,
		"PATH="+filepath.Join(jdk, "bin")+string(os.PathListSeparator)+os.Getenv("PATH"))

	aar := filepath.Join(app, "app", "libs", "play.aar")
	if err := os.MkdirAll(filepath.Dir(aar), 0o755); err != nil {
		return err
	}
	fmt.Println("Building the game for", targets+". The first time takes some minutes.")
	args := []string{"run", "github.com/hajimehoshi/ebiten/v2/cmd/ebitenmobile@" + version, "bind",
		"-target", targets, "-androidapi", oldest, "-javapkg", "dev.gatepath",
		// Phones with memory pages of 16 KB don't load libraries laid out for 4.
		"-ldflags", "-s -w -extldflags=-Wl,-z,max-page-size=16384",
		"-o", aar}
	if tags != "" {
		args = append(args, "-tags", tags)
	}
	if err := run(env, "", "go", append(args, "./mobile/play")...); err != nil {
		return fmt.Errorf("building the game: %w", err)
	}
	if library {
		fmt.Println("Made", aar)
		return nil
	}

	task, made := "assembleDebug", filepath.Join(app, "app", "build", "outputs", "apk", "debug", "app-debug.apk")
	if bundle {
		task, made = "bundleRelease", filepath.Join(app, "app", "build", "outputs", "bundle", "release", "app-release.aab")
	}
	gradle, err := filepath.Abs(filepath.Join(app, "gradlew"))
	if err != nil {
		return err
	}
	args = []string{task}
	if lobby = strings.TrimSpace(lobby); lobby != "" {
		args = append(args, "-Plobby="+lobby)
	}
	if runtime.GOOS == "windows" {
		err = run(env, app, gradle+".bat", args...)
	} else { // through sh, as a zip may lose the mark that it can be run
		err = run(env, app, "sh", append([]string{gradle}, args...)...)
	}
	if err != nil {
		return fmt.Errorf("building the app: %w", err)
	}
	fmt.Println("Made", made)
	if !install || bundle {
		return nil
	}
	adb := filepath.Join(sdk, "platform-tools", exe("adb"))
	if err := run(env, "", adb, "install", "-r", made); err != nil {
		return fmt.Errorf("installing: %w (is a phone connected, with USB debugging on?)", err)
	}
	return run(env, "", adb, "shell", "am", "start", "-n", "dev.gatepath.debug/dev.gatepath.MainActivity")
}

func run(env []string, dir, name string, args ...string) error {
	c := exec.Command(name, args...)
	c.Env, c.Dir = env, dir
	c.Stdin, c.Stdout, c.Stderr = os.Stdin, os.Stdout, os.Stderr
	return c.Run()
}

// ebiten is the version of Ebitengine in go.mod: tool and library must match.
func ebiten(mod string) (string, error) {
	m := regexp.MustCompile(`(?m)^\s*(?:require\s+)?github\.com/hajimehoshi/ebiten/v2\s+(v\S+)`).FindStringSubmatch(mod)
	if m == nil {
		return "", errors.New("go.mod doesn't say which version of Ebitengine to use")
	}
	return m[1], nil
}

func findSDK() (string, error) {
	home, _ := os.UserHomeDir()
	places := []string{os.Getenv("ANDROID_HOME"), os.Getenv("ANDROID_SDK_ROOT")}
	switch runtime.GOOS {
	case "windows":
		places = append(places, filepath.Join(os.Getenv("LOCALAPPDATA"), "Android", "Sdk"))
	case "darwin":
		places = append(places, filepath.Join(home, "Library", "Android", "sdk"))
	default:
		places = append(places, filepath.Join(home, "Android", "Sdk"))
	}
	sdk := first(places, "platforms")
	if sdk == "" {
		return "", errors.New("no Android SDK found. Install Android Studio and start it once, or set ANDROID_HOME")
	}
	const how = " In Android Studio: Settings > Languages & Frameworks > Android SDK"
	if _, err := os.Stat(filepath.Join(sdk, "platforms", platform)); err != nil {
		return "", fmt.Errorf("the SDK in %s lacks %s.%s > SDK Platforms", sdk, platform, how)
	}
	if l, _ := filepath.Glob(filepath.Join(sdk, "ndk", "*", "source.properties")); len(l) == 0 && os.Getenv("ANDROID_NDK_HOME") == "" {
		return "", fmt.Errorf("the SDK in %s has no NDK.%s > SDK Tools > NDK (Side by side)", sdk, how)
	}
	return sdk, nil
}

func findJDK() (string, error) {
	home, _ := os.UserHomeDir()
	javac := filepath.Join("bin", exe("javac"))
	places := []string{os.Getenv("JAVA_HOME")}
	switch runtime.GOOS {
	case "windows":
		places = append(places, filepath.Join(os.Getenv("ProgramFiles"), "Android", "Android Studio", "jbr"),
			filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs", "Android Studio", "jbr"))
	case "darwin":
		places = append(places, "/Applications/Android Studio.app/Contents/jbr/Contents/Home")
	default:
		places = append(places, "/opt/android-studio/jbr", "/usr/local/android-studio/jbr",
			filepath.Join(home, "android-studio", "jbr"), "/snap/android-studio/current/jbr")
	}
	if p, err := exec.LookPath("javac"); err == nil {
		if p, err = filepath.EvalSymlinks(p); err == nil {
			places = append(places, filepath.Dir(filepath.Dir(p)))
		}
	}
	if jdk := first(places, javac); jdk != "" {
		return jdk, nil
	}
	return "", errors.New("no JDK found. Android Studio brings one: set JAVA_HOME to its jbr folder, or to another JDK, 17 or newer")
}

// first is the first of some folders that holds what is looked for.
func first(places []string, what string) string {
	for _, p := range places {
		if p == "" {
			continue
		}
		if _, err := os.Stat(filepath.Join(p, what)); err == nil {
			return p
		}
	}
	return ""
}

func exe(name string) string {
	if runtime.GOOS == "windows" {
		return name + ".exe"
	}
	return name
}
