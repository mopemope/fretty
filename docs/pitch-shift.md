# Pitch shift

In the [library](rig.md) press j and enter, for example, `-7 0.75`. Enter commits both values together and Esc cancels. Integer semitones range from −24 to +24 and mix runs from dry (0) to fully shifted (1). Zero or missing values disable the effect.

Processing runs once after the gate before the first stage. The tuner still reads PRE. Dry sound has no latency compensation so attacks may double. See [offline measurements](history-pitch-shift.md).
