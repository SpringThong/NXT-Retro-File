/* SPDX-License-Identifier: MIT */
/* Test only: the player interface without decoding, logging the gain it is given. */
#include "../../vendor/movie/include/nxt_mv_tube.h"
#include <stdio.h>
#include <string.h>
static Uint32 since;static double at;static bool paused,only;
static double where(void){return at+(paused?0:(SDL_GetTicks()-since)/1000.0);}
static bool init(int mode){(void)mode;at=0;paused=false;return true;}
static void quit(void){}
static bool opened(const MVTubeSource*s){only=s->audio_only;since=SDL_GetTicks();return true;}
static void hold(bool v){at=where();since=SDL_GetTicks();paused=v;}
static void seek(double v){at=v;since=SDL_GetTicks();}
static void gain(float v){fprintf(stderr,"fake gain %.2f\n",v);}
static void status(MVTubeStatus*s){memset(s,0,sizeof(*s));s->state=paused?MVT_PAUSED:MVT_PLAYING;s->position=where();s->duration=180;s->audio_only=only;strcpy(s->acodec,"flac 48 kHz");}
static void logger(void(*f)(const char*)){(void)f;}
static bool paint(SDL_Surface*s,const SDL_Rect*r,bool force){(void)force;SDL_FillRect(s,r,0xff000000|SDL_GetTicks());return true;}
static const MVTubeAPI api={.abi=6,.init=init,.quit=quit,.open=opened,.pause=hold,.seek=seek,.gain=gain,.status=status,.logger=logger,.paint=paint};
const MVTubeAPI*nxt_tube_api_v1(void){return &api;}
