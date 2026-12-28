package dev.gatepath;

import android.app.Activity;
import android.app.AlertDialog;
import android.graphics.Typeface;
import android.text.InputFilter;
import android.text.InputType;
import android.view.Gravity;
import android.view.View;
import android.view.WindowManager;
import android.view.inputmethod.EditorInfo;
import android.widget.Button;
import android.widget.EditText;
import android.widget.LinearLayout;
import android.widget.ScrollView;
import android.widget.TextView;

import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;

import dev.gatepath.play.Play;

/**
 * The form to make an account, sign in, set a new password or sign out. It
 * does what web/index.html does for browsers. The lobby tells the game itself
 * once somebody has signed in or out.
 */
final class SignIn {
    private static final int BAD = 0xFFFF8F86;
    private static final ExecutorService LINE = Executors.newSingleThreadExecutor();

    private final Activity a;
    private final AlertDialog box;
    private final TextView text, plain, code, wrong;
    private final EditText name, recovery, password;
    private final Button go, other, lost, close;
    private String page;

    /** @param who is signed in, empty for nobody */
    SignIn(Activity a, String who) {
        this.a = a;
        LinearLayout form = new LinearLayout(a);
        form.setOrientation(LinearLayout.VERTICAL);
        int side = dp(20);
        form.setPadding(side, dp(8), side, dp(12));

        text = words(form);
        code = words(form);
        code.setTypeface(Typeface.MONOSPACE);
        code.setTextSize(18);
        code.setTextIsSelectable(true);
        code.setGravity(Gravity.CENTER);
        plain = words(form);
        plain.setText("This server isn't encrypted: anyone on the network could read the password. Use one you use nowhere else.");
        plain.setTextColor(BAD);
        name = field(form, "Name", InputType.TYPE_TEXT_FLAG_NO_SUGGESTIONS, 16);
        name.setAutofillHints(View.AUTOFILL_HINT_USERNAME);
        recovery = field(form, "Recovery code",
                InputType.TYPE_TEXT_FLAG_NO_SUGGESTIONS | InputType.TYPE_TEXT_FLAG_CAP_CHARACTERS, 40);
        recovery.setImportantForAutofill(View.IMPORTANT_FOR_AUTOFILL_NO);
        password = field(form, "Password", InputType.TYPE_TEXT_VARIATION_PASSWORD, 128);
        password.setAutofillHints(View.AUTOFILL_HINT_PASSWORD);
        password.setImeOptions(EditorInfo.IME_ACTION_DONE | EditorInfo.IME_FLAG_NO_EXTRACT_UI);
        password.setOnEditorActionListener((v, action, e) -> {
            if (action == EditorInfo.IME_ACTION_DONE) {
                send();
                return true;
            }
            return false;
        });
        wrong = words(form);
        wrong.setTextColor(BAD);
        go = button(form);
        go.setOnClickListener(v -> send());
        other = button(form);
        other.setOnClickListener(v -> turn(page.equals("login") ? "register" : "login"));
        lost = button(form);
        lost.setText("Lost your password?");
        lost.setOnClickListener(v -> turn("reset"));
        close = button(form);
        close.setText("Close");

        ScrollView all = new ScrollView(a);
        all.addView(form);
        box = new AlertDialog.Builder(a).setTitle(" ").setView(all).create();
        close.setOnClickListener(v -> box.dismiss());
        turn(who.isEmpty() ? "login" : "logout");
        if (!who.isEmpty()) {
            box.setTitle(who);
        }
    }

    void show() {
        if (box.getWindow() != null) {
            box.getWindow().setSoftInputMode(WindowManager.LayoutParams.SOFT_INPUT_ADJUST_RESIZE);
        }
        box.show();
    }

    private int dp(int n) {
        return Math.round(n * a.getResources().getDisplayMetrics().density);
    }

    private TextView words(LinearLayout form) {
        TextView v = new TextView(a);
        v.setPadding(0, dp(6), 0, dp(6));
        form.addView(v);
        return v;
    }

    private EditText field(LinearLayout form, String hint, int kind, int most) {
        EditText v = new EditText(a);
        v.setHint(hint);
        v.setInputType(InputType.TYPE_CLASS_TEXT | kind);
        v.setImeOptions(EditorInfo.IME_ACTION_NEXT | EditorInfo.IME_FLAG_NO_EXTRACT_UI);
        v.setFilters(new InputFilter[] {new InputFilter.LengthFilter(most)});
        form.addView(v);
        return v;
    }

    private Button button(LinearLayout form) {
        Button b = new Button(a);
        b.setAllCaps(false);
        form.addView(b);
        return b;
    }

    private static void show(View v, boolean on) {
        v.setVisibility(on ? View.VISIBLE : View.GONE);
    }

    private void turn(String to) {
        page = to;
        String title = "", says = "", pass = "", does = "", leads = "";
        switch (to) {
            case "login":
                title = does = "Sign in";
                pass = "Password";
                leads = "No account? Make one";
                break;
            case "register":
                title = "Make an account";
                says = "Your rating comes along and follows you to other devices.";
                pass = "Password, at least 8 characters";
                does = "Make it";
                leads = "Have one? Sign in";
                break;
            case "reset":
                title = "New password";
                says = "With the recovery code you got with your account or your last new password. Other devices are signed out.";
                pass = "New password, at least 8 characters";
                does = "Set it";
                leads = "Back to signing in";
                break;
            case "logout":
                says = "You are signed in on this phone.";
                does = "Sign out";
                break;
            case "saved":
                title = "Recovery code";
                says = "The only way back in if you lose your password. It is shown this once: write it down.";
                does = "I have it";
                break;
        }
        boolean secret = !pass.isEmpty();
        if (!title.isEmpty()) {
            box.setTitle(title);
        }
        text.setText(says);
        show(text, !says.isEmpty());
        show(code, to.equals("saved"));
        show(plain, secret && Play.plain());
        show(name, secret);
        show(recovery, to.equals("reset"));
        show(password, secret);
        password.setHint(pass);
        password.setText("");
        wrong.setText("");
        show(wrong, false);
        go.setText(does);
        other.setText(leads);
        show(other, !leads.isEmpty());
        show(lost, to.equals("login"));
        show(close, !to.equals("saved"));
        box.setCancelable(!to.equals("saved")); // a tap beside the box would lose the code
    }

    private void send() {
        if (page.equals("saved")) {
            box.dismiss();
            return;
        }
        if (!go.isEnabled()) {
            return;
        }
        go.setEnabled(false);
        show(wrong, false);
        String what = page, who = name.getText().toString();
        String back = what.equals("reset") ? recovery.getText().toString() : "";
        String pass = password.getText().toString();
        LINE.execute(() -> {
            String got = "", failed = null;
            try {
                got = Play.account(what, who, back, pass);
            } catch (Exception e) {
                failed = String.valueOf(e.getMessage());
            }
            String fresh = got, error = failed;
            a.runOnUiThread(() -> answered(fresh, error));
        });
    }

    private void answered(String fresh, String error) {
        go.setEnabled(true);
        if (error != null) {
            wrong.setText(error);
            show(wrong, true);
            return;
        }
        if (fresh.isEmpty()) {
            if (box.isShowing()) {
                box.dismiss();
            }
            return;
        }
        if (a.isFinishing()) {
            return;
        }
        turn("saved");
        code.setText(fresh);
        if (!box.isShowing()) { // closed before the answer came: the code must still be seen
            box.show();
        }
    }
}
