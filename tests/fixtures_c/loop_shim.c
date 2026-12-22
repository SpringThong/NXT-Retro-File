/* SPDX-License-Identifier: MIT */
/* Test only, LD_PRELOAD: drives the app's real main loop. Timed key presses, a
   wall clock with a chosen start, and a log line for every frame presented. */
#define _GNU_SOURCE
#include <SDL.h>
#include <dlfcn.h>
#include <signal.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <time.h>
static Uint32 begun;static struct{Uint32 at;SDL_Keycode key;int quit;}steps[64];static int count,cursor,ready;
static unsigned long long frame,bar;
static void setup(void){
 if(ready)return;ready=1;begun=SDL_GetTicks();const char*s=getenv("NXT_SHIM_KEYS");char*copy=strdup(s?s:""),*save=NULL;
 for(char*t=strtok_r(copy,"+",&save);t&&count<64;t=strtok_r(NULL,"+",&save)){char*n=strchr(t,':');steps[count].at=atoi(t);
  if(n&&!strcmp(n+1,"quit"))steps[count].quit=1;else steps[count].key=n?SDL_GetKeyFromName(n+1):0;count++;}
 free(copy);
}
static Uint32 elapsed(void){return begun?SDL_GetTicks()-begun:0;}
int SDL_PollEvent(SDL_Event*e){
 static int(*real)(SDL_Event*);if(!real)real=dlsym(RTLD_NEXT,"SDL_PollEvent");setup();
 if(cursor<count&&elapsed()>=steps[cursor].at){
  fprintf(stderr,"shim key %u %s\n",elapsed(),steps[cursor].quit?"quit":SDL_GetKeyName(steps[cursor].key));
  if(steps[cursor++].quit){raise(SIGTERM);return 0;}
  memset(e,0,sizeof(*e));e->type=SDL_KEYDOWN;e->key.keysym.sym=steps[cursor-1].key;
  SDL_Event up;memset(&up,0,sizeof(up));up.type=SDL_KEYUP;up.key.keysym=e->key.keysym;SDL_PushEvent(&up);return 1;}
 return real(e);
}
static unsigned long long hash(const unsigned char*p,int pitch,int x,int y,int w,int h){
 unsigned long long v=1469598103934665603ULL;for(int r=y;r<y+h;r++){const Uint32*q=(const Uint32*)(p+r*pitch)+x;for(int c=r&3;c<w;c+=4)v=(v^q[c])*1099511628211ULL;}return v;}
int SDL_UpdateTexture(SDL_Texture*t,const SDL_Rect*r,const void*p,int pitch){
 static int(*real)(SDL_Texture*,const SDL_Rect*,const void*,int);if(!real)real=dlsym(RTLD_NEXT,"SDL_UpdateTexture");
 int w=0,h=0;SDL_QueryTexture(t,NULL,NULL,&w,&h);frame=hash(p,pitch,0,0,w,h);bar=hash(p,pitch,w*7/10,0,w/10,h*42/480);return real(t,r,p,pitch);
}
void SDL_RenderPresent(SDL_Renderer*r){
 static void(*real)(SDL_Renderer*);if(!real)real=dlsym(RTLD_NEXT,"SDL_RenderPresent");real(r);
 fprintf(stderr,"shim frame %u %016llx %016llx\n",elapsed(),frame,bar);
}
time_t time(time_t*out){
 struct timespec now;clock_gettime(CLOCK_REALTIME,&now);const char*s=getenv("NXT_SHIM_CLOCK");
 time_t v=s?(time_t)(atoll(s)+elapsed()/1000):now.tv_sec;if(out)*out=v;return v;
}
