# plug-ins, an effect plug-in, a shared reverb and a sidechain.
# Needs Dexed, Surge XT, sfizz and Dragonfly Reverb installed, and the piano:
#   susynth-sonicpi instruments install piano
use_bpm :link
bus :hall, plugin: "Dragonfly Hall Reverb", "Dry Level" => 0

live_loop :drums do
  sample :bd_haus
  sleep 0.5
  send :hall, 0.3 do
    sample :drum_snare_hard, amp: 0.6
  end
  sleep 0.5
end

live_loop :keys do
  use_plugin "Dexed"
  play [:c3, :e3, :g3].tick, sustain: 0.4
  sleep 0.5
end

live_loop :pad do
  use_plugin "Surge XT", preset: "Analog Pad"
  with_fx :compressor, sidechain: :drums, threshold: 0.05, slope_above: 0.2 do
    play [:c2, :g2].choose, sustain: 1.5, vel: 0.7
    sleep 2
  end
end

live_loop :piano do
  use_plugin sfz: "piano"
  play_pattern_timed [:e4, :g4, :c5], [0.5], sustain: 0.4
  sleep 0.5
end

live_loop :lead do
  with_plugin_fx "Dragonfly Plate Reverb", mix: 0.4 do
    use_synth :pluck
    play :c5, amp: 0.5
    sleep 1
  end
end
