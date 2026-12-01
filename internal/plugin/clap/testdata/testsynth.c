// testsynth: a tiny CLAP instrument for susynth's tests. It plays a sine
// for each held note, has one parameter (Gain, id 7) and saves its state
// (the gain). Only the parts of the CLAP API it uses are declared here, as
// clap/clap.h lays them out (CLAP 1.x, MIT licence).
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

#define VOICES 16
typedef struct { clap_plugin_t plugin; const clap_host_t *host; double rate, gain; int key[VOICES]; double phase[VOICES], vel[VOICES]; } synth_t;

static const char *features[] = {"instrument", "synthesizer", NULL};
static const clap_plugin_descriptor_t desc = {{1, 2, 0}, "org.susynth.testsynth", "Test Synth", "susynth", "", "", "", "1.0", "a sine per note", features};

static bool p_init(const clap_plugin_t *p) { return true; }
static void p_destroy(const clap_plugin_t *p) { free(p->plugin_data); }
// With TESTSYNTH_CHATTY set it prints to standard output, with no end of
// line, as some real plug-ins do: a host that shares that pipe must cope.
static bool p_activate(const clap_plugin_t *p, double rate, uint32_t a, uint32_t b) {
  ((synth_t *)p->plugin_data)->rate = rate;
  if (getenv("TESTSYNTH_CHATTY")) { const char *m = "a plug-in talking on standard output"; if (write(1, m, strlen(m)) < 0) return true; }
  return true;
}
static void p_deactivate(const clap_plugin_t *p) {}
static bool p_start(const clap_plugin_t *p) { return true; }
static void p_stop(const clap_plugin_t *p) {}
static void p_reset(const clap_plugin_t *p) {}

static void handle(synth_t *s, const clap_event_header_t *h) {
  if (h->space_id != 0) return;
  if (h->type == 0 || h->type == 1) {
    const clap_event_note_t *n = (const clap_event_note_t *)h;
    for (int v = 0; v < VOICES; v++) {
      if (h->type == 0 && s->key[v] < 0) { s->key[v] = n->key; s->vel[v] = n->velocity; s->phase[v] = 0; return; }
      if (h->type == 1 && s->key[v] == n->key) { s->key[v] = -1; return; }
    }
  } else if (h->type == 5) {
    const clap_event_param_value_t *pv = (const clap_event_param_value_t *)h;
    if (pv->param_id == 7) s->gain = pv->value;
  }
}

static int32_t p_process(const clap_plugin_t *p, const clap_process_t *pr) {
  synth_t *s = p->plugin_data;
  uint32_t n = pr->in_events ? pr->in_events->size(pr->in_events) : 0, next = 0;
  float *l = pr->audio_outputs[0].data32[0], *r = pr->audio_outputs[0].data32[1];
  for (uint32_t i = 0; i < pr->frames_count; i++) {
    while (next < n) {
      const clap_event_header_t *h = pr->in_events->get(pr->in_events, next);
      if (h->time > i) break;
      handle(s, h);
      next++;
    }
    double out = 0;
    for (int v = 0; v < VOICES; v++) {
      if (s->key[v] < 0) continue;
      double f = 440.0 * pow(2.0, (s->key[v] - 69) / 12.0);
      out += sin(s->phase[v]) * s->vel[v];
      s->phase[v] += 2 * M_PI * f / s->rate;
    }
    l[i] = r[i] = (float)(out * s->gain);
  }
  return 1;
}

static uint32_t params_count(const clap_plugin_t *p) { return 1; }
static bool params_info(const clap_plugin_t *p, uint32_t i, clap_param_info_t *info) {
  if (i != 0) return false;
  memset(info, 0, sizeof *info);
  info->id = 7; strcpy(info->name, "Gain"); strcpy(info->module, "Out");
  info->min_value = 0; info->max_value = 1; info->default_value = 0.5;
  return true;
}
static bool params_value(const clap_plugin_t *p, uint32_t id, double *v) { if (id != 7) return false; *v = ((synth_t *)p->plugin_data)->gain; return true; }
static bool params_to_text(const clap_plugin_t *p, uint32_t id, double v, char *b, uint32_t n) { return false; }
static bool params_to_value(const clap_plugin_t *p, uint32_t id, const char *t, double *v) { return false; }
static void params_flush(const clap_plugin_t *p, const clap_input_events_t *in, const clap_output_events_t *out) {
  uint32_t n = in->size(in);
  for (uint32_t i = 0; i < n; i++) handle(p->plugin_data, in->get(in, i));
}
static const clap_plugin_params_t params = {params_count, params_info, params_value, params_to_text, params_to_value, params_flush};

static bool state_save(const clap_plugin_t *p, const clap_ostream_t *os) {
  double g = ((synth_t *)p->plugin_data)->gain;
  return os->write(os, &g, sizeof g) == sizeof g;
}
static bool state_load(const clap_plugin_t *p, const clap_istream_t *is) {
  double g;
  if (is->read(is, &g, sizeof g) != sizeof g) return false;
  ((synth_t *)p->plugin_data)->gain = g;
  return true;
}
static const clap_plugin_state_t state = {state_save, state_load};

static const void *p_ext(const clap_plugin_t *p, const char *id) {
  if (!strcmp(id, "clap.params")) return &params;
  if (!strcmp(id, "clap.state")) return &state;
  return NULL;
}
static void p_main(const clap_plugin_t *p) {}

static uint32_t f_count(const clap_plugin_factory_t *f) { return 1; }
static const clap_plugin_descriptor_t *f_desc(const clap_plugin_factory_t *f, uint32_t i) { return i == 0 ? &desc : NULL; }
static const clap_plugin_t *f_create(const clap_plugin_factory_t *f, const clap_host_t *host, const char *id) {
  if (strcmp(id, desc.id)) return NULL;
  if (!host || !host->name) return NULL; // a host must say who it is
  synth_t *s = calloc(1, sizeof *s);
  s->host = host; s->gain = 0.5; s->rate = 48000;
  for (int v = 0; v < VOICES; v++) s->key[v] = -1;
  s->plugin = (clap_plugin_t){&desc, s, p_init, p_destroy, p_activate, p_deactivate, p_start, p_stop, p_reset, p_process, p_ext, p_main};
  s->plugin.plugin_data = s;
  return &s->plugin;
}
static const clap_plugin_factory_t factory = {f_count, f_desc, f_create};

static bool e_init(const char *path) { return path != NULL; }
static void e_deinit(void) {}
static const void *e_factory(const char *id) { return strcmp(id, "clap.plugin-factory") ? NULL : &factory; }
__attribute__((visibility("default"))) const clap_plugin_entry_t clap_entry = {{1, 2, 0}, e_init, e_deinit, e_factory};
