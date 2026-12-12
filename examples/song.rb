# a song in sections: Alt+j and Alt+J move between them as it plays.
# The Rhodes is a free instrument: susynth-sonicpi instruments install rhodes
use_bpm 124

song repeat: true do
  section :intro, bars: 4 do
    live_loop(:drums) { sample :bd_haus; sleep 1 }
  end

  section :verse, bars: 8 do
    live_loop(:drums) { sample :bd_haus; sleep 1 }
    live_loop :keys do
      use_synth :sfz, file: "rhodes"
      play chord(:e3, :minor7), sustain: 1.5, vel: 0.6
      sleep 2
    end
    live_loop :bass do
      use_synth :tb303
      play (ring :e2, :e2, :g2, :a2).tick, release: 0.2, cutoff: 90
      sleep 0.5
    end
  end

  section :chorus, bars: 8 do
    live_loop :drums do
      sample :bd_haus
      sleep 0.5
      sample :drum_snare_hard, amp: 0.7
      sleep 0.5
    end
    live_loop :keys do
      use_synth :sfz, file: "rhodes"
      play chord(:g3, :major7), sustain: 1.5, vel: 0.8
      sleep 2
    end
    live_loop :bass do
      use_synth :tb303
      play (ring :g2, :g2, :b2, :d3).tick, release: 0.2, cutoff: 100
      sleep 0.5
    end
  end
end
