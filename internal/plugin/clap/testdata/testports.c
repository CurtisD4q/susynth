// testports: a CLAP effect with more audio ports than most, for susynth's
// tests: two stereo inputs (the second a side input) and three outputs (the
// second mono). It passes its first input to its first output (adding the
// side input's left to the left, so a sidechain can be told), and checks
// the host gave it every port it declared: a host that gives fewer would
// have it write outside its buffers. It fails the block if not.
#include <math.h>
#include <stdbool.h>
#include <stdint.h>
#include <stdlib.h>
#include <string.h>
#include <unistd.h>

typedef struct { uint32_t major, minor, revision; } clap_version_t;
typedef struct { uint32_t size, time; uint16_t space_id, type; uint32_t flags; } clap_event_header_t;
typedef struct { clap_event_header_t header; int32_t note_id; int16_t port_index, channel, key; double velocity; } clap_event_note_t;
typedef struct { clap_event_header_t header; uint32_t param_id; void *cookie; int32_t note_id; int16_t port_index, channel, key; double value; } clap_event_param_value_t;
typedef struct clap_input_events { void *ctx; uint32_t (*size)(const struct clap_input_events *); const clap_event_header_t *(*get)(const struct clap_input_events *, uint32_t); } clap_input_events_t;
typedef struct clap_output_events { void *ctx; bool (*try_push)(const struct clap_output_events *, const clap_event_header_t *); } clap_output_events_t;
typedef struct { float **data32; double **data64; uint32_t channel_count, latency; uint64_t constant_mask; } clap_audio_buffer_t;
typedef struct { int64_t steady_time; uint32_t frames_count; const void *transport; const clap_audio_buffer_t *audio_inputs; clap_audio_buffer_t *audio_outputs; uint32_t audio_inputs_count, audio_outputs_count; const clap_input_events_t *in_events; const clap_output_events_t *out_events; } clap_process_t;
typedef struct clap_host { clap_version_t clap_version; void *host_data; const char *name, *vendor, *url, *version; const void *(*get_extension)(const struct clap_host *, const char *); void (*request_restart)(const struct clap_host *); void (*request_process)(const struct clap_host *); void (*request_callback)(const struct clap_host *); } clap_host_t;
typedef struct { clap_version_t clap_version; const char *id, *name, *vendor, *url, *manual_url, *support_url, *version, *description; const char *const *features; } clap_plugin_descriptor_t;
typedef struct clap_plugin { const clap_plugin_descriptor_t *desc; void *plugin_data; bool (*init)(const struct clap_plugin *); void (*destroy)(const struct clap_plugin *); bool (*activate)(const struct clap_plugin *, double, uint32_t, uint32_t); void (*deactivate)(const struct clap_plugin *); bool (*start_processing)(const struct clap_plugin *); void (*stop_processing)(const struct clap_plugin *); void (*reset)(const struct clap_plugin *); int32_t (*process)(const struct clap_plugin *, const clap_process_t *); const void *(*get_extension)(const struct clap_plugin *, const char *); void (*on_main_thread)(const struct clap_plugin *); } clap_plugin_t;
typedef struct clap_plugin_factory { uint32_t (*get_plugin_count)(const struct clap_plugin_factory *); const clap_plugin_descriptor_t *(*get_plugin_descriptor)(const struct clap_plugin_factory *, uint32_t); const clap_plugin_t *(*create_plugin)(const struct clap_plugin_factory *, const clap_host_t *, const char *); } clap_plugin_factory_t;
typedef struct { clap_version_t clap_version; bool (*init)(const char *); void (*deinit)(void); const void *(*get_factory)(const char *); } clap_plugin_entry_t;
typedef struct { uint32_t id, flags; void *cookie; char name[256]; char module[1024]; double min_value, max_value, default_value; } clap_param_info_t;
typedef struct { uint32_t (*count)(const clap_plugin_t *); bool (*get_info)(const clap_plugin_t *, uint32_t, clap_param_info_t *); bool (*get_value)(const clap_plugin_t *, uint32_t, double *); bool (*value_to_text)(const clap_plugin_t *, uint32_t, double, char *, uint32_t); bool (*text_to_value)(const clap_plugin_t *, uint32_t, const char *, double *); void (*flush)(const clap_plugin_t *, const clap_input_events_t *, const clap_output_events_t *); } clap_plugin_params_t;
typedef struct clap_ostream { void *ctx; int64_t (*write)(const struct clap_ostream *, const void *, uint64_t); } clap_ostream_t;
typedef struct clap_istream { void *ctx; int64_t (*read)(const struct clap_istream *, void *, uint64_t); } clap_istream_t;
typedef struct { bool (*save)(const clap_plugin_t *, const clap_ostream_t *); bool (*load)(const clap_plugin_t *, const clap_istream_t *); } clap_plugin_state_t;


typedef struct { uint32_t id; char name[256]; uint32_t flags, channel_count; const char *port_type; uint32_t in_place_pair; } clap_audio_port_info_t;
typedef struct { uint32_t (*count)(const clap_plugin_t *, bool); bool (*get)(const clap_plugin_t *, uint32_t, bool, clap_audio_port_info_t *); } clap_plugin_audio_ports_t;

static const char *features[] = {"audio-effect", NULL};
static const clap_plugin_descriptor_t desc = {{1, 2, 0}, "org.susynth.testports", "Test Ports", "susynth", "", "", "", "1.0", "ports to spare", features};
static const uint32_t in_ch[] = {2, 2}, out_ch[] = {2, 1, 2};

static bool p_init(const clap_plugin_t *p) { return true; }
static void p_destroy(const clap_plugin_t *p) { free((void *)p); }
static bool p_activate(const clap_plugin_t *p, double rate, uint32_t a, uint32_t b) { return true; }
static void p_void(const clap_plugin_t *p) {}
static bool p_start(const clap_plugin_t *p) { return true; }

static int32_t p_process(const clap_plugin_t *p, const clap_process_t *pr) {
  if (pr->audio_inputs_count != 2 || pr->audio_outputs_count != 3) return 0;
  for (int i = 0; i < 2; i++) if (pr->audio_inputs[i].channel_count != in_ch[i] || !pr->audio_inputs[i].data32) return 0;
  for (int i = 0; i < 3; i++) if (pr->audio_outputs[i].channel_count != out_ch[i] || !pr->audio_outputs[i].data32) return 0;
  float side = 0;
  for (uint32_t i = 0; i < pr->frames_count; i++) {
    side += pr->audio_inputs[1].data32[0][i] + pr->audio_inputs[1].data32[1][i]; // read every input
    pr->audio_outputs[0].data32[0][i] = pr->audio_inputs[0].data32[0][i] + pr->audio_inputs[1].data32[0][i]; // the side input is heard on the left
    pr->audio_outputs[0].data32[1][i] = pr->audio_inputs[0].data32[1][i] * 0.5f;
    pr->audio_outputs[1].data32[0][i] = 1; // and write every output
    pr->audio_outputs[2].data32[0][i] = pr->audio_outputs[2].data32[1][i] = side;
  }
  return 1;
}

static uint32_t ports_count(const clap_plugin_t *p, bool in) { return in ? 2 : 3; }
static bool ports_get(const clap_plugin_t *p, uint32_t i, bool in, clap_audio_port_info_t *info) {
  if (i >= (in ? 2u : 3u)) return false;
  memset(info, 0, sizeof *info);
  info->id = i; info->channel_count = in ? in_ch[i] : out_ch[i]; info->flags = i == 0; info->in_place_pair = 0xffffffff;
  strcpy(info->name, in ? "in" : "out");
  return true;
}
static const clap_plugin_audio_ports_t ports = {ports_count, ports_get};
static const void *p_ext(const clap_plugin_t *p, const char *id) { return strcmp(id, "clap.audio-ports") ? NULL : &ports; }

static const clap_plugin_t *f_create(const struct clap_plugin_factory *f, const clap_host_t *host, const char *id) {
  if (strcmp(id, desc.id)) return NULL;
  clap_plugin_t *p = calloc(1, sizeof *p);
  *p = (clap_plugin_t){&desc, NULL, p_init, p_destroy, p_activate, p_void, p_start, p_void, p_void, p_process, p_ext, p_void};
  return p;
}
static uint32_t f_count(const struct clap_plugin_factory *f) { return 1; }
static const clap_plugin_descriptor_t *f_desc(const struct clap_plugin_factory *f, uint32_t i) { return i == 0 ? &desc : NULL; }
static const clap_plugin_factory_t factory = {f_count, f_desc, f_create};
static bool e_init(const char *path) { return true; }
static void e_deinit(void) {}
static const void *e_factory(const char *id) { return strcmp(id, "clap.plugin-factory") ? NULL : &factory; }
const clap_plugin_entry_t clap_entry = {{1, 2, 0}, e_init, e_deinit, e_factory};
