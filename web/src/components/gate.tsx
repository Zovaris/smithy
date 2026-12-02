// Gate is what the app shows when the daemon refuses or does not answer. Loaded lazily: a working
// first load never needs it.
import { EmptyState } from "@zovaris/sephiro/empty-state";
import "@zovaris/sephiro/css/empty-state.css";
import Splash from "./splash";

export default function Gate({ denied, error }: { denied: boolean; error: string }) {
  return (
    <div class="gate">
      <Splash />
      <EmptyState role="alert" icon={null}
        title={denied ? "Not signed in" : "The daemon did not answer"}
        description={denied ? <>Run <code>smithy web</code> and open the link it prints.</> : <>{error}. Is <code>smithy daemon</code> running?</>} />
    </div>
  );
}
