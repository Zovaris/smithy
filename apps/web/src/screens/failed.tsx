import { Btn, Empty } from "../kit/kit";

/** Failed stands where a page's content would be when it could not be read: what, why, and one more try. */
export const Failed = ({ what, err, again }: { what: string; err: string; again: () => void }) => (
  <Empty i="warn" t={`Could not read ${what}`} d={err}>
    <Btn i="turn" on={again}>
      Try again
    </Btn>
  </Empty>
);
