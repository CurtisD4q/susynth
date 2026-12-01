// testsynth: a tiny VST3 instrument for susynth's tests, in plain C. It
// plays a sine for each held note, has one parameter (Gain, id 7) and saves
// its state (the gain). It is one object answering to three interfaces
// (IComponent, IAudioProcessor, IEditController), each a table of functions
// in the order the VST 3 headers declare them; only what it uses of the
// format is declared here.
#include <math.h>
#include <stdint.h>
#include <stdlib.h>
#include <string.h>

typedef int32_t tresult;
enum { kOk = 0, kFalse = 1, kNoInterface = -1 };
typedef char TUID[16];
typedef uint16_t String128[128];

typedef struct { char vendor[64], url[256], email[128]; int32_t flags; } PFactoryInfo;
typedef struct { TUID cid; int32_t cardinality; char category[32], name[64]; } PClassInfo;
typedef struct { TUID cid; int32_t cardinality; char category[32], name[64]; uint32_t classFlags; char subCategories[128], vendor[64], version[64], sdkVersion[64]; } PClassInfo2;
typedef struct { int32_t mediaType, direction, channelCount; String128 name; int32_t busType; uint32_t flags; } BusInfo;
typedef struct { int32_t processMode, symbolicSampleSize, maxSamplesPerBlock; double sampleRate; } ProcessSetup;
typedef struct { int32_t numChannels; uint64_t silenceFlags; float **channelBuffers32; } AudioBusBuffers;
typedef struct { int32_t processMode, symbolicSampleSize, numSamples, numInputs, numOutputs; AudioBusBuffers *inputs, *outputs; void *inputParameterChanges, *outputParameterChanges, *inputEvents, *outputEvents, *processContext; } ProcessData;
typedef struct { int16_t channel, pitch; float tuning, velocity; int32_t length, noteId; } NoteOnEvent;
typedef struct { int16_t channel, pitch; float velocity; int32_t noteId; float tuning; } NoteOffEvent;
typedef struct { int32_t busIndex, sampleOffset; double ppqPosition; uint16_t flags, type; union { NoteOnEvent noteOn; NoteOffEvent noteOff; void *align[3]; } u; } Event; // the real union holds pointers, so it starts on an 8-byte line: 48 bytes in all
typedef struct { uint32_t id; String128 title, shortTitle, units; int32_t stepCount; double defaultNormalizedValue; int32_t unitId, flags; } ParameterInfo;

_Static_assert(sizeof(Event) == 48 && sizeof(ProcessData) == 80 && sizeof(ParameterInfo) == 792 && sizeof(BusInfo) == 276 && sizeof(PClassInfo2) == 440, "layout");

// calling entry n of another object's table
#define VT(obj) (*(void ***)(obj))
#define STREAM_READ(s, buf, n, got) ((tresult (*)(void *, void *, int32_t, int32_t *))VT(s)[3])(s, buf, n, got)
#define STREAM_WRITE(s, buf, n, got) ((tresult (*)(void *, void *, int32_t, int32_t *))VT(s)[4])(s, buf, n, got)

static const TUID iidFUnknown = {0, 0, 0, 0, 0, 0, 0, 0, (char)0xc0, 0, 0, 0, 0, 0, 0, 0x46};
static const TUID iidFactory = {0x7a, 0x4d, (char)0x81, 0x1c, 0x52, 0x11, 0x4a, 0x1f, (char)0xae, (char)0xd9, (char)0xd2, (char)0xee, 0x0b, 0x43, (char)0xbf, (char)0x9f};
static const TUID iidFactory2 = {0x00, 0x07, (char)0xb6, 0x50, (char)0xf2, 0x4b, 0x4c, 0x0b, (char)0xa4, 0x64, (char)0xed, (char)0xb9, (char)0xf0, 0x0b, 0x2a, (char)0xbb};
static const TUID iidPluginBase = {0x22, (char)0x88, (char)0x8d, (char)0xdb, 0x15, 0x6e, 0x45, (char)0xae, (char)0x83, 0x58, (char)0xb3, 0x48, 0x08, 0x19, 0x06, 0x25};
static const TUID iidComponent = {(char)0xe8, 0x31, (char)0xff, 0x31, (char)0xf2, (char)0xd5, 0x43, 0x01, (char)0x92, (char)0x8e, (char)0xbb, (char)0xee, 0x25, 0x69, 0x78, 0x02};
static const TUID iidProcessor = {0x42, 0x04, 0x3f, (char)0x99, (char)0xb7, (char)0xda, 0x45, 0x3c, (char)0xa5, 0x69, (char)0xe7, (char)0x9d, (char)0x9a, (char)0xae, (char)0xc3, 0x3d};
static const TUID iidController = {(char)0xdc, (char)0xd7, (char)0xbb, (char)0xe3, 0x77, 0x42, 0x44, (char)0x8d, (char)0xa8, 0x74, (char)0xaa, (char)0xcc, (char)0x97, (char)0x9c, 0x75, (char)0x9e};
static const TUID classID = {'s', 'u', 's', 'y', 'n', 't', 'h', ' ', 't', 'e', 's', 't', 's', 'y', 'n', '1'};

#define VOICES 16
typedef struct {
  void **comp, **proc, **ctrl; // the three interfaces: a pointer to any of these is the object, seen one way
  int refs;
  double rate, gain; // gain is what the sound uses; it changes on the frame a block says
  double shown;      // what the controller shows: set at once
  int key[VOICES];
  double phase[VOICES], vel[VOICES];
} synth_t;

static void *vtComp[14], *vtProc[11], *vtCtrl[18];
#define FROM_COMP(p) ((synth_t *)(p))
#define FROM_PROC(p) ((synth_t *)((char *)(p) - sizeof(void *)))
#define FROM_CTRL(p) ((synth_t *)((char *)(p) - 2 * sizeof(void *)))

static tresult query(synth_t *s, const TUID id, void **out) {
  if (!memcmp(id, iidFUnknown, 16) || !memcmp(id, iidPluginBase, 16) || !memcmp(id, iidComponent, 16)) *out = &s->comp;
  else if (!memcmp(id, iidProcessor, 16)) *out = &s->proc;
  else if (!memcmp(id, iidController, 16)) *out = &s->ctrl;
  else { *out = NULL; return kNoInterface; }
  s->refs++;
  return kOk;
}
static uint32_t unref(synth_t *s) { if (--s->refs == 0) { free(s); return 0; } return s->refs; }
static tresult c_query(void *p, const TUID id, void **out) { return query(FROM_COMP(p), id, out); }
static tresult p_query(void *p, const TUID id, void **out) { return query(FROM_PROC(p), id, out); }
static tresult e_query(void *p, const TUID id, void **out) { return query(FROM_CTRL(p), id, out); }
static uint32_t c_addref(void *p) { return ++FROM_COMP(p)->refs; }
static uint32_t p_addref(void *p) { return ++FROM_PROC(p)->refs; }
static uint32_t e_addref(void *p) { return ++FROM_CTRL(p)->refs; }
static uint32_t c_release(void *p) { return unref(FROM_COMP(p)); }
static uint32_t p_release(void *p) { return unref(FROM_PROC(p)); }
static uint32_t e_release(void *p) { return unref(FROM_CTRL(p)); }

static tresult ok1(void *p) { return kOk; }
static tresult ok2(void *p, void *a) { return kOk; }
static tresult no2(void *p, void *a) { return kFalse; }

// IComponent
static tresult c_setIoMode(void *p, int32_t m) { return kOk; }
static int32_t c_busCount(void *p, int32_t type, int32_t dir) { return (type == 0 && dir == 1) || (type == 1 && dir == 0) ? 1 : 0; }
static tresult c_busInfo(void *p, int32_t type, int32_t dir, int32_t i, BusInfo *b) {
  if (i != 0 || c_busCount(p, type, dir) == 0) return kFalse;
  memset(b, 0, sizeof *b);
  b->mediaType = type; b->direction = dir; b->channelCount = type == 0 ? 2 : 1; b->flags = 1;
  b->name[0] = 'M'; b->name[1] = 'a'; b->name[2] = 'i'; b->name[3] = 'n';
  return kOk;
}
static tresult c_routing(void *p, void *a, void *b) { return kFalse; }
static tresult c_activateBus(void *p, int32_t type, int32_t dir, int32_t i, uint8_t on) { return kOk; }
static tresult c_setActive(void *p, uint8_t on) { return kOk; }
static tresult c_setState(void *p, void *stream) {
  double g; int32_t got = 0;
  if (!stream || STREAM_READ(stream, &g, 8, &got) != kOk || got != 8) return kFalse;
  FROM_COMP(p)->gain = FROM_COMP(p)->shown = g;
  return kOk;
}
static tresult c_getState(void *p, void *stream) {
  int32_t wrote = 0;
  return stream && STREAM_WRITE(stream, &FROM_COMP(p)->gain, 8, &wrote) == kOk && wrote == 8 ? kOk : kFalse;
}

// IAudioProcessor
static tresult p_setBusArr(void *p, void *in, int32_t ni, void *out, int32_t no) { return kOk; }
static tresult p_getBusArr(void *p, int32_t dir, int32_t i, uint64_t *arr) { *arr = 3; return kOk; }
static tresult p_canProcess(void *p, int32_t size) { return size == 0 ? kOk : kFalse; }
static uint32_t p_zero(void *p) { return 0; }
static tresult p_setup(void *p, ProcessSetup *s) { FROM_PROC(p)->rate = s->sampleRate; return kOk; }
static tresult p_setProcessing(void *p, uint8_t on) { return kOk; }

typedef struct { int at; int kind; int key; double v; } change_t; // kind 0 on, 1 off, 2 gain

static tresult p_process(void *p, ProcessData *d) {
  synth_t *s = FROM_PROC(p);
  change_t ch[256]; int n = 0;
  void *ev = d->inputEvents, *pc = d->inputParameterChanges;
  if (ev) {
    int32_t count = ((int32_t (*)(void *))VT(ev)[3])(ev);
    for (int32_t i = 0; i < count && n < 256; i++) {
      Event e;
      if (((tresult (*)(void *, int32_t, Event *))VT(ev)[4])(ev, i, &e) != kOk) continue;
      if (e.type == 0) ch[n++] = (change_t){e.sampleOffset, 0, e.u.noteOn.pitch, e.u.noteOn.velocity};
      else if (e.type == 1) ch[n++] = (change_t){e.sampleOffset, 1, e.u.noteOff.pitch, 0};
    }
  }
  if (pc) {
    int32_t count = ((int32_t (*)(void *))VT(pc)[3])(pc);
    for (int32_t i = 0; i < count; i++) {
      void *q = ((void *(*)(void *, int32_t))VT(pc)[4])(pc, i);
      if (!q || ((uint32_t (*)(void *))VT(q)[3])(q) != 7) continue;
      int32_t points = ((int32_t (*)(void *))VT(q)[4])(q);
      for (int32_t k = 0; k < points && n < 256; k++) {
        int32_t off; double v;
        if (((tresult (*)(void *, int32_t, int32_t *, double *))VT(q)[5])(q, k, &off, &v) == kOk) ch[n++] = (change_t){off, 2, 0, v};
      }
    }
  }
  if (d->numOutputs < 1 || d->outputs[0].numChannels < 2) return kOk;
  float *L = d->outputs[0].channelBuffers32[0], *R = d->outputs[0].channelBuffers32[1];
  for (int32_t i = 0; i < d->numSamples; i++) {
    for (int k = 0; k < n; k++) {
      if (ch[k].at != i) continue;
      if (ch[k].kind == 2) { s->gain = ch[k].v; continue; }
      for (int v = 0; v < VOICES; v++) {
        if (ch[k].kind == 0 && s->key[v] < 0) { s->key[v] = ch[k].key; s->vel[v] = ch[k].v; s->phase[v] = 0; break; }
        if (ch[k].kind == 1 && s->key[v] == ch[k].key) { s->key[v] = -1; break; }
      }
    }
    double x = 0;
    for (int v = 0; v < VOICES; v++) {
      if (s->key[v] < 0) continue;
      x += sin(s->phase[v]) * s->vel[v];
      s->phase[v] += 2 * M_PI * 440.0 * pow(2, (s->key[v] - 69) / 12.0) / s->rate;
    }
    L[i] = R[i] = (float)(x * s->gain);
  }
  return kOk;
}

// IEditController
static int32_t e_paramCount(void *p) { return 1; }
static tresult e_paramInfo(void *p, int32_t i, ParameterInfo *info) {
  if (i != 0) return kFalse;
  memset(info, 0, sizeof *info);
  info->id = 7; info->defaultNormalizedValue = 0.5; info->flags = 1;
  const char *t = "Gain";
  for (int k = 0; t[k]; k++) info->title[k] = info->shortTitle[k] = t[k];
  return kOk;
}
static tresult e_no3(void *p, uint32_t id, void *a, void *b) { return kFalse; }
static double e_same(void *p, uint32_t id, double v) { return v; }
static double e_get(void *p, uint32_t id) { return id == 7 ? FROM_CTRL(p)->shown : 0; }
static tresult e_set(void *p, uint32_t id, double v) { if (id != 7) return kFalse; FROM_CTRL(p)->shown = v; return kOk; }
static void *e_view(void *p, const char *name) { return NULL; }

// the factory: one object, never freed
static void **factory[1];
static void *vtFactory[8];
static tresult f_query(void *p, const TUID id, void **out) {
  if (!memcmp(id, iidFUnknown, 16) || !memcmp(id, iidFactory, 16) || !memcmp(id, iidFactory2, 16)) { *out = p; return kOk; }
  *out = NULL;
  return kNoInterface;
}
static uint32_t f_ref(void *p) { return 1; }
static tresult f_info(void *p, PFactoryInfo *i) { memset(i, 0, sizeof *i); strcpy(i->vendor, "susynth"); return kOk; }
static int32_t f_count(void *p) { return 1; }
static tresult f_class(void *p, int32_t n, PClassInfo *c) {
  if (n != 0) return kFalse;
  memset(c, 0, sizeof *c);
  memcpy(c->cid, classID, 16); c->cardinality = 0x7fffffff;
  strcpy(c->category, "Audio Module Class"); strcpy(c->name, "Test Synth 3");
  return kOk;
}
static tresult f_class2(void *p, int32_t n, PClassInfo2 *c) {
  if (n != 0) return kFalse;
  memset(c, 0, sizeof *c);
  f_class(p, n, (PClassInfo *)c);
  strcpy(c->subCategories, "Instrument|Synth"); strcpy(c->vendor, "susynth"); strcpy(c->version, "1.0"); strcpy(c->sdkVersion, "VST 3.7");
  return kOk;
}
static tresult f_create(void *p, const TUID cid, const TUID iid, void **out) {
  *out = NULL;
  if (memcmp(cid, classID, 16)) return kFalse;
  synth_t *s = calloc(1, sizeof *s);
  s->comp = vtComp; s->proc = vtProc; s->ctrl = vtCtrl;
  s->rate = 48000; s->gain = s->shown = 0.5;
  for (int v = 0; v < VOICES; v++) s->key[v] = -1;
  tresult r = query(s, iid, out); // takes the first reference
  if (r != kOk) free(s);
  return r;
}

__attribute__((visibility("default"))) void *GetPluginFactory(void) {
  if (!factory[0]) {
    void *f[] = {f_query, f_ref, f_ref, f_info, f_count, f_class, f_create, f_class2};
    memcpy(vtFactory, f, sizeof f);
    void *c[] = {c_query, c_addref, c_release, ok2, ok1, no2, c_setIoMode, c_busCount, c_busInfo, c_routing, c_activateBus, c_setActive, c_setState, c_getState};
    memcpy(vtComp, c, sizeof c);
    void *pr[] = {p_query, p_addref, p_release, p_setBusArr, p_getBusArr, p_canProcess, p_zero, p_setup, p_setProcessing, p_process, p_zero};
    memcpy(vtProc, pr, sizeof pr);
    void *e[] = {e_query, e_addref, e_release, ok2, ok1, ok2, ok2, ok2, e_paramCount, e_paramInfo, e_no3, e_no3, e_same, e_same, e_get, e_set, ok2, e_view};
    memcpy(vtCtrl, e, sizeof e);
    factory[0] = vtFactory;
  }
  return factory;
}
__attribute__((visibility("default"))) int ModuleEntry(void *handle) { return 1; }
__attribute__((visibility("default"))) int ModuleExit(void) { return 1; }
