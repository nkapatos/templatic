// The global client entry: loaded on every page. Optional hooks live here;
// component behavior is generated from the .templc scripts.
import "./menu";
import "./dialog";
import "./search";
import "./sortable";
import "./intl";

// Tailwind's output joins the bundle here, fingerprinted and linked by
// templatic.Head; its url() images are copied under hashed names.
import "./tailwind.out.css";
