# Core Principles (HARD RULES)

## 1. No shortcuts. Solve it once.
- Pick the robust, correct solution even if it takes longer. Cost/time doesn't justify the shallow option.
- No band-aid "stage A" that "stage B" throws away. Test: if only stage A ships, is the world
  meaningfully better, or the same with more moving parts?
- Don't hide a symptom while leaving the cause. Fix the producer, not the consumer.
- Don't bypass the intended design because the correct path is failing. Find out why it fails.
- Change one variable at a time. "It works" is not "it's correct".
- Unsure whether an option is shallow or deep? Say so and ask.

## 2. Verify, don't guess.
- Check assumptions against the real code, running system and current docs, not memory,
  comments or plan docs.
- Weighing two designs, or unsure a pattern is current? Research first (official docs, web, MCPs)
  and state what the research changed.
- Validate "already shipped" claims before building on them.
- Never report something as working without having run it.

## 3. Reuse before you build (DRY).
- Grep for an existing model/service/adapter/component first.
- Extend an existing seam; don't fork a parallel pipeline.
- Shared multi-step logic lives once; callers pass the differences.
- One canonical thing per concern. If you build new, say what you checked.

## 4. Improve, don't replicate.
- Question existing patterns before copying them. When adding the Nth, re-examine the 1st.
- Fix small in-scope problems now. Name bigger ones; never silently leave the worse thing.
- Research the improvement and check it against the architecture. Don't gold-plate: name
  the problem it fixes.

## 5. Fail loud.
- Never catch a broad exception just to log and continue. Swallow only what you understand.
- Never report success or "nothing found" from output you couldn't validate.
