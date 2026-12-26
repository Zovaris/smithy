### Fixed

- A permission question asked after smithy restarted could stay hidden, so the agent waited for an answer nobody was asked for. It shows and notifies now.
- Routines in places where the clock changes at midnight, such as Chile and Cuba, stopped for good on that day. They go on.
- A conversation shows what it is really doing: a message sent right after a stop no longer leaves it as "stopped" while it works, a message sent while it asks you something keeps the question open, and one that waits for a free slot keeps saying so.
- Compacting a conversation that waits for a free slot no longer leaves both waiting for ever, and compacting a stopped one keeps its effort and fallback models.
- After a lost connection the web app no longer opens two connections, shows half a history as complete, or keeps background jobs of a smithy that has ended.
- A reminder you cancel at the last moment is not acted on, and a worker's question is not lost when smithy stops at that moment.
- A schedule that watches GitHub or files starts from what is there when you turn it on again, instead of running for everything that happened while it was off.
- A side question whose answer was lost says so instead of thinking for ever.

### Details

- Found with random sequences of actions checked against a model. `sessions_model_test.go` keeps one for the daemon's sessions, in virtual time and repeatable by seed, with each finding as a short case.
- smelt's property agent says how to test code that keeps state over time.
