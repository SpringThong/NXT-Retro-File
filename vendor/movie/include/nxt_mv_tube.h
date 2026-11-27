#ifndef NXT_MV_TUBE_H
#define NXT_MV_TUBE_H
#include <stdbool.h>
#include <SDL.h>
typedef enum { MVT_IDLE, MVT_LOADING, MVT_BUFFERING, MVT_PLAYING, MVT_PAUSED, MVT_ENDED, MVT_ERROR } MVTubeStateKind;
typedef struct {
    MVTubeStateKind state;
    double position, duration, buffered;   /* seconds; buffered = seconds ahead */
    int width, height;
    double fps;
    char vcodec[24], acodec[24];
    double video_kbps;
    unsigned decoded, dropped;
    int av_offset_ms;
    bool live, audio_only, hw, pcm_delivered;
    bool seeking; /* ABI 6: waiting for demux/decoder or vendor seek completion */
    bool routing;int output_mode; /* 0 disconnected USB device, 1 analog, 2 USB */
    float speed;
    char error[160];
    double shown_fps; unsigned presented, underruns; /* -1 shown_fps: ROM does not expose presentation counters */
} MVTubeStatus;

typedef struct {
    const char *video_url; long long video_size; int video_height; double video_fps; const char *video_codec; double video_kbps;
    const char *audio_url; long long audio_size;
    const char *muxed_url;   /* progressive file or HLS manifest */
    const char *headers, *user_agent;
    bool live, audio_only;
    double start;
    const char *local_video, *local_audio;  /* downloaded files */
    double duration_hint;
    double timeline_offset; /* ABI 5: global start of a clipped VOD playlist */
    int output_height; /* requested VPU decoded-frame target, when ROM supports it */
} MVTubeSource;

bool MVTube_init(int audio_mode);
bool MVTube_setAudioMode(int mode);   /* 0 auto, 1 speaker, 2 USB DAC */
bool MVTube_usbOutput(void);
void MVTube_quit(void);
bool MVTube_open(const MVTubeSource *);
void MVTube_close(void);
void MVTube_togglePause(void);
void MVTube_setPaused(bool);
void MVTube_seek(double seconds);
void MVTube_setSpeed(float);
bool MVTube_switchVideo(const MVTubeSource *); /* keeps audio and position */
void MVTube_setAvOffset(int ms);
double MVTube_latencyMs(void);
bool MVTube_switching(void);
void MVTube_status(MVTubeStatus *);
void MVTube_releaseTexture(void);
bool MVTube_active(void);
void MVTube_setGain(float);
bool MVTube_draw(SDL_Surface *, const SDL_Rect *);
typedef struct {
 unsigned abi;
 bool (*init)(int);
 void (*quit)(void);
 bool (*open)(const MVTubeSource *);
 void (*pause)(bool);
 void (*seek)(double);
 void (*gain)(float);
 void (*status)(MVTubeStatus *);
 bool (*draw)(SDL_Surface *, const SDL_Rect *);
 void (*logger)(void (*)(const char *));
 bool (*paint)(SDL_Surface *, const SDL_Rect *, bool force);
 bool (*route)(int mode);
 bool (*present)(SDL_Renderer *, const SDL_Rect *, bool force);
 void (*offset)(int milliseconds);
 void (*visible)(bool show);
} MVTubeAPI;

#endif
