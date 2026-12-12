import { createRoot } from "react-dom/client";

import App from "./App";
import "@fontsource-variable/manrope";
import "@fontsource-variable/dm-sans";
import "./styles.css";

const root = document.getElementById("root");
if (!root) throw new Error("Application root was not found.");

createRoot(root).render(<App />);
