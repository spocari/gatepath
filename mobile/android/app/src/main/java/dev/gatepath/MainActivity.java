package dev.gatepath;

import android.app.Activity;
import android.app.AlertDialog;
import android.content.ActivityNotFoundException;
import android.content.Context;
import android.content.Intent;
import android.content.SharedPreferences;
import android.graphics.Insets;
import android.graphics.Rect;
import android.net.Uri;
import android.os.Build;
import android.os.Bundle;
import android.text.InputType;
import android.view.DisplayCutout;
import android.view.KeyEvent;
import android.view.View;
import android.view.Window;
import android.view.WindowInsets;
import android.view.WindowInsetsController;
import android.view.WindowManager;
import android.view.inputmethod.EditorInfo;
import android.widget.EditText;
import android.widget.FrameLayout;
import android.widget.Toast;
import android.window.OnBackInvokedDispatcher;

import java.io.ByteArrayOutputStream;
import java.io.IOException;
import java.io.InputStream;
import java.io.OutputStream;
import java.util.Collections;

import dev.gatepath.play.EbitenView;
import dev.gatepath.play.Phone;
import dev.gatepath.play.Play;

/** The game's window, and what the game needs of the phone (mobile/play). */
public class MainActivity extends Activity implements Phone {
    private SharedPreferences kept;
    private EbitenView game;

    private static final int SAVE = 1, OPEN = 2; // what the file picker is for
    private byte[] toSave;
    private long opening; // the number of the file asked for

    @Override
    protected void onCreate(Bundle state) {
        super.onCreate(state);
        kept = getSharedPreferences("game", Context.MODE_PRIVATE);
        Play.start(this, BuildConfig.LOBBY);

        Window w = getWindow();
        w.addFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON);
        if (Build.VERSION.SDK_INT >= 28) { // draw beside a notch too
            WindowManager.LayoutParams p = w.getAttributes();
            p.layoutInDisplayCutoutMode = Build.VERSION.SDK_INT >= 30
                    ? WindowManager.LayoutParams.LAYOUT_IN_DISPLAY_CUTOUT_MODE_ALWAYS
                    : WindowManager.LayoutParams.LAYOUT_IN_DISPLAY_CUTOUT_MODE_SHORT_EDGES;
            w.setAttributes(p);
        }
        if (Build.VERSION.SDK_INT >= 30) {
            w.setDecorFitsSystemWindows(false);
        }

        FrameLayout root = new FrameLayout(this);
        game = new EbitenView(this);
        root.addView(game, new FrameLayout.LayoutParams(
                FrameLayout.LayoutParams.MATCH_PARENT, FrameLayout.LayoutParams.MATCH_PARENT));
        root.setOnApplyWindowInsetsListener((v, insets) -> {
            notch(v, insets);
            return insets;
        });
        if (Build.VERSION.SDK_INT >= 29) { // a thumb walking near the edge is no back swipe
            root.addOnLayoutChangeListener((v, l, t, r, b, ol, ot, or, ob) ->
                    v.setSystemGestureExclusionRects(Collections.singletonList(new Rect(0, 0, r - l, b - t))));
        }
        setContentView(root);
        hideBars();

        if (Build.VERSION.SDK_INT >= 33) {
            getOnBackInvokedDispatcher().registerOnBackInvokedCallback(
                    OnBackInvokedDispatcher.PRIORITY_DEFAULT, this::back);
        }
    }

    /** The game draws under a notch but keeps its buttons clear of it. */
    private void notch(View root, WindowInsets insets) {
        int left = 0, top = 0, right = 0, bottom = 0;
        if (Build.VERSION.SDK_INT >= 30) {
            Insets c = insets.getInsets(WindowInsets.Type.displayCutout());
            left = c.left;
            top = c.top;
            right = c.right;
            bottom = c.bottom;
        } else if (Build.VERSION.SDK_INT >= 28 && insets.getDisplayCutout() != null) {
            DisplayCutout c = insets.getDisplayCutout();
            left = c.getSafeInsetLeft();
            top = c.getSafeInsetTop();
            right = c.getSafeInsetRight();
            bottom = c.getSafeInsetBottom();
        }
        float dp = getResources().getDisplayMetrics().density;
        root.setPadding(left, 0, right, 0);
        Play.insets(Math.round(top / dp), Math.round(bottom / dp));
    }

    @SuppressWarnings("deprecation") // the old way, for Android 10 and before
    private void hideBars() {
        View v = getWindow().getDecorView();
        if (Build.VERSION.SDK_INT >= 30) {
            WindowInsetsController c = v.getWindowInsetsController();
            if (c != null) {
                c.setSystemBarsBehavior(WindowInsetsController.BEHAVIOR_SHOW_TRANSIENT_BARS_BY_SWIPE);
                c.hide(WindowInsets.Type.systemBars());
            }
            return;
        }
        v.setSystemUiVisibility(View.SYSTEM_UI_FLAG_IMMERSIVE_STICKY
                | View.SYSTEM_UI_FLAG_FULLSCREEN | View.SYSTEM_UI_FLAG_HIDE_NAVIGATION
                | View.SYSTEM_UI_FLAG_LAYOUT_STABLE | View.SYSTEM_UI_FLAG_LAYOUT_FULLSCREEN
                | View.SYSTEM_UI_FLAG_LAYOUT_HIDE_NAVIGATION);
    }

    @Override
    public void onWindowFocusChanged(boolean has) {
        super.onWindowFocusChanged(has);
        if (has) {
            hideBars(); // a dialog or the keyboard brings them back
        }
    }

    @Override
    protected void onPause() {
        super.onPause();
        game.suspendGame();
    }

    @Override
    protected void onResume() {
        super.onResume();
        game.resumeGame();
    }

    @Override
    protected void onDestroy() {
        super.onDestroy();
        // A game that has lost its window can't move to another: the next
        // start has to be a fresh one.
        System.exit(0);
    }

    /** Closes what is open in the game, or else leaves it. */
    private void back() {
        if (!Play.back()) {
            moveTaskToBack(true);
        }
    }

    /** Before Android 13 back is a key. The game's view would swallow it. */
    @Override
    public boolean dispatchKeyEvent(KeyEvent e) {
        if (e.getKeyCode() != KeyEvent.KEYCODE_BACK) {
            return super.dispatchKeyEvent(e);
        }
        if (e.getAction() == KeyEvent.ACTION_UP && !e.isCanceled()) {
            back();
        }
        return true;
    }

    // What the game asks for, from a thread of its own.

    @Override
    public String load(String key) {
        return kept.getString(key, "");
    }

    @Override
    public void save(String key, String value) {
        kept.edit().putString(key, value).apply();
    }

    @Override
    public void ask(long number, String kind, String what, String was) {
        runOnUiThread(() -> {
            if (isFinishing()) {
                return;
            }
            EditText line = new EditText(this);
            switch (kind) {
                case "address":
                    line.setInputType(InputType.TYPE_CLASS_TEXT | InputType.TYPE_TEXT_VARIATION_URI);
                    line.setHint("192.168.1.5:8080");
                    break;
                case "code":
                    line.setInputType(InputType.TYPE_CLASS_TEXT | InputType.TYPE_TEXT_FLAG_CAP_CHARACTERS
                            | InputType.TYPE_TEXT_FLAG_NO_SUGGESTIONS);
                    break;
                default:
                    line.setInputType(InputType.TYPE_CLASS_TEXT | InputType.TYPE_TEXT_FLAG_CAP_WORDS);
            }
            // Not a full-screen editor when the phone lies on its side.
            line.setImeOptions(EditorInfo.IME_ACTION_DONE | EditorInfo.IME_FLAG_NO_EXTRACT_UI);
            line.setText(was);
            line.selectAll();
            FrameLayout box = new FrameLayout(this);
            int side = Math.round(20 * getResources().getDisplayMetrics().density);
            box.setPadding(side, side / 2, side, 0);
            box.addView(line);
            AlertDialog d = new AlertDialog.Builder(this)
                    .setTitle(what)
                    .setView(box)
                    .setPositiveButton(android.R.string.ok, (x, y) -> Play.answer(number, line.getText().toString()))
                    .setNegativeButton(android.R.string.cancel, null)
                    .create();
            line.setOnEditorActionListener((v, action, e) -> {
                if (action != EditorInfo.IME_ACTION_DONE) {
                    return false;
                }
                d.getButton(AlertDialog.BUTTON_POSITIVE).performClick();
                return true;
            });
            showWithKeyboard(d);
            line.requestFocus();
        });
    }

    @Override
    public void saveFile(String name, byte[] data) {
        runOnUiThread(() -> {
            toSave = data;
            pick(new Intent(Intent.ACTION_CREATE_DOCUMENT).putExtra(Intent.EXTRA_TITLE, name), SAVE);
        });
    }

    @Override
    public void openFile(long number) {
        runOnUiThread(() -> {
            opening = number;
            pick(new Intent(Intent.ACTION_OPEN_DOCUMENT), OPEN);
        });
    }

    @SuppressWarnings("deprecation") // the new way needs a library
    private void pick(Intent what, int why) {
        // Any type: phones don't know a replay's.
        what.addCategory(Intent.CATEGORY_OPENABLE)
                .setType(why == SAVE ? "application/octet-stream" : "*/*");
        try {
            startActivityForResult(what, why);
        } catch (ActivityNotFoundException e) {
            toast("There is no app for files");
        }
    }

    @Override
    protected void onActivityResult(int why, int result, Intent answer) {
        super.onActivityResult(why, result, answer);
        byte[] data = toSave;
        long number = opening;
        if (why == SAVE) {
            toSave = null;
        }
        Uri at = result == RESULT_OK && answer != null ? answer.getData() : null;
        if (at == null) {
            return;
        }
        if (why == SAVE && data != null) {
            new Thread(() -> write(at, data)).start();
        } else if (why == OPEN) {
            new Thread(() -> read(at, number)).start();
        }
    }

    private void write(Uri to, byte[] data) {
        try (OutputStream out = getContentResolver().openOutputStream(to)) {
            if (out == null) {
                throw new IOException();
            }
            out.write(data);
        } catch (IOException | RuntimeException e) {
            toast("The replay couldn't be saved");
        }
    }

    private void read(Uri from, long number) {
        ByteArrayOutputStream all = new ByteArrayOutputStream();
        try (InputStream in = getContentResolver().openInputStream(from)) {
            if (in == null) {
                throw new IOException();
            }
            byte[] part = new byte[1 << 16];
            for (int n; (n = in.read(part)) >= 0; ) {
                all.write(part, 0, n);
                if (all.size() > Play.MaxFile) {
                    Play.opened(number, new byte[0], "That is no replay");
                    return;
                }
            }
        } catch (IOException | RuntimeException e) {
            Play.opened(number, new byte[0], "That file can't be read");
            return;
        }
        Play.opened(number, all.toByteArray(), "");
    }

    private void toast(String what) {
        runOnUiThread(() -> Toast.makeText(this, what, Toast.LENGTH_LONG).show());
    }

    static void showWithKeyboard(AlertDialog d) {
        Window w = d.getWindow();
        if (w != null) {
            w.setSoftInputMode(WindowManager.LayoutParams.SOFT_INPUT_STATE_VISIBLE
                    | WindowManager.LayoutParams.SOFT_INPUT_ADJUST_RESIZE);
        }
        d.show();
    }

    @Override
    public void signIn(String name) {
        runOnUiThread(() -> {
            if (!isFinishing()) {
                new SignIn(this, name).show();
            }
        });
    }
}
