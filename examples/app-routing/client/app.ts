// The global client entry: loaded on every page. Each hook is its own
// module; an element opts in with ui.Hook(name, args) in the markup.
import "./menu";
import "./theme";
import "./dialog";
import "./search";
import "./reset";
import "./sortable";
import "./intl";

// Tailwind's output joins the bundle here, fingerprinted and linked by
// templatic.Head; its url() images are copied under hashed names.
import "./tailwind.out.css";

// Experimental opt-in: body-swap navigation layered on the existing runtime.
import "./nav";
