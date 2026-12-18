// Runs the program given by ?wasm= in a web worker. See package worker.
import "./wasm_exec.js";
import { run } from "./hogosuru.js";

// The messages received before the program listens are kept for it.
const early = [];
const keep = (e) => early.push(e.data);
addEventListener("message", keep);
globalThis.hogosuruEarly = () => {
  removeEventListener("message", keep);
  return early.splice(0);
};

run(new URL(import.meta.url).searchParams.get("wasm")).catch((e) => {
  // Reported to the page as an error event.
  setTimeout(() => { throw e; });
});
