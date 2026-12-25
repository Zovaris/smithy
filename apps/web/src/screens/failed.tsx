import { Btn, Empty } from "../kit/kit";

/** Failed stands where a page's content would be when it could not be read: what, why, and one more try. */
export const Failed = ({
  what,
  err,
  again,
  did = "read",
}: {
  what: string;
  err: string;
  again: () => void;
  did?: string;
}) => (
  <Empty i="warn" t={`Could not ${did} ${what}`} d={err}>
    <Btn i="turn" on={again}>
      Try again
    </Btn>
  </Empty>
);
