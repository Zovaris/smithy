import { Component, type ComponentChildren } from "preact";
import { UNREACHABLE } from "../lib/auth";

// A chunk the browser cannot fetch reads as the daemon being unreachable, not the loader's words.
const LOAD = /dynamically imported module|preload CSS|Importing a module script failed|error loading dynamically/i;

// Boundary keeps a view that fails to load or draw (its code chunk unreachable with the daemon
// down, a render error) from blanking the app: the view's place says what happened and how to
// retry, and the rest of the app keeps working. key it by the view so moving on clears it.
export class Boundary extends Component<{ children: ComponentChildren; what: string }, { err: string }> {
  state = { err: "" };
  componentDidCatch(e: unknown) {
    const m = String((e as Error)?.message ?? e);
    this.setState({ err: LOAD.test(m) ? UNREACHABLE : m });
  }
  render() {
    if (!this.state.err) return this.props.children;
    return (
      <div class="view-fail" role="alert">
        <p>
          {this.props.what} could not load: {this.state.err}.
        </p>
        <p class="t3">
          Check the daemon is running (smithy status), then{" "}
          <a href="" onClick={(e) => (e.preventDefault(), location.reload())}>
            reload the page
          </a>
          .
        </p>
      </div>
    );
  }
}

// Pending is a view on its way: nothing for a fast load, "Opening…" once it takes a while.
export const Pending = ({ what }: { what: string }) => (
  <div class="view-wait" role="status">
    Opening {what}…
  </div>
);
