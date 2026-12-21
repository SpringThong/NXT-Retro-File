/* SPDX-License-Identifier: MIT */
#define _GNU_SOURCE
#include "app.h"
#include "json.h"
#include <sys/socket.h>
#include <arpa/inet.h>
#include <unistd.h>
#include <errno.h>
#include <string.h>
#include <stdlib.h>
#include <stdio.h>
typedef struct{char id[80];int64_t done;Uint32 tick;double speed;}Rate;static Rate rates[128];static int nextRate;
static int port;static char token[128];static __thread char response[2*1024*1024];
int clientInit(void){const char*ready=getenv("NXT_FILE_READY");if(!ready)ready="data/worker.ready";FILE*f=fopen(ready,"r");if(!f)return 0;int n=fscanf(f,"%d %127s",&port,token);fclose(f);return n==2&&port>0;}
static int sendall(int fd,const char*p,int n){while(n){ssize_t k=send(fd,p,n,MSG_NOSIGNAL);if(k<=0)return -1;p+=k;n-=k;}return 0;}
int api(const char*method,const char*route,const char*body,char*out,int cap){out[0]=0;int fd=socket(AF_INET,SOCK_STREAM|SOCK_CLOEXEC,0);if(fd<0)return -1;struct timeval tv={4,0};setsockopt(fd,SOL_SOCKET,SO_RCVTIMEO,&tv,sizeof(tv));setsockopt(fd,SOL_SOCKET,SO_SNDTIMEO,&tv,sizeof(tv));struct sockaddr_in addr={.sin_family=AF_INET,.sin_port=htons(port)};inet_pton(AF_INET,"127.0.0.1",&addr.sin_addr);if(connect(fd,(void*)&addr,sizeof(addr))){close(fd);return -1;}char h[12000];int len=body?strlen(body):0;int hn=snprintf(h,sizeof(h),"%s %s HTTP/1.1\r\nHost: 127.0.0.1:%d\r\nX-NXT-Token: %s\r\nConnection: close\r\nContent-Type: application/json\r\nContent-Length: %d\r\n\r\n",method,route,port,token,len);if(hn<0||hn>=(int)sizeof(h)||sendall(fd,h,hn)|| (len&&sendall(fd,body,len))){close(fd);return -1;}int n=0;while(n<(int)sizeof(response)-1){int k=recv(fd,response+n,sizeof(response)-1-n,0);if(k==0)break;if(k<0){close(fd);return -1;}n+=k;}close(fd);response[n]=0;char*sep=strstr(response,"\r\n\r\n");if(!sep)return -1;int code=0;sscanf(response,"HTTP/%*s %d",&code);char*b=sep+4;int count=n-(b-response);if(count>=cap)return -1;/* Go uses chunked encoding for larger JSON replies. */
 if(strcasestr(response,"Transfer-Encoding: chunked")&&strcasestr(response,"Transfer-Encoding: chunked")<sep){int used=0;char*p=b,*end=response+n;while(p<end){char*e=strstr(p,"\r\n");if(!e)return -1;long k=strtol(p,NULL,16);if(k==0)break;p=e+2;if(k<0||p+k>end||used+k>=cap)return -1;memcpy(out+used,p,k);used+=k;p+=k+2;}out[used]=0;}else{memcpy(out,b,count);out[count]=0;}return code;}
void urlEncode(const char*s,char*out,int cap){int n=0;for(;*s&&n<cap-4;s++){unsigned char c=*s;if((c>='a'&&c<='z')||(c>='A'&&c<='Z')||(c>='0'&&c<='9')||c=='-'||c=='_'||c=='.'||c=='~')out[n++]=c;else n+=snprintf(out+n,cap-n,"%%%02X",c);}out[n]=0;}
static void parseTask(int t,Task*out,int upload){memset(out,0,sizeof(*out));jstr(jget(t,"id"),out->id,sizeof(out->id));jstr(jget(t,"name"),out->name,sizeof(out->name));jstr(jget(t,"state"),out->state,sizeof(out->state));jstr(jget(t,"detail"),out->detail,sizeof(out->detail));jstr(jget(t,"error"),out->error,sizeof(out->error));jstr(jget(t,"dest"),out->dest,sizeof(out->dest));out->total=jint(jget(t,upload?"size":"total"));out->done=jint(jget(t,upload?"offset":"done"));out->started=jint(jget(t,"started"));out->skipped=jint(jget(t,"skipped"));out->upload=upload;out->directory=jbool(jget(t,"directory"));Uint32 now=SDL_GetTicks();Rate*rate=NULL;for(int i=0;i<128;i++)if(!strcmp(rates[i].id,out->id)){rate=&rates[i];break;}if(!rate){rate=&rates[(nextRate++)%128];memset(rate,0,sizeof(*rate));snprintf(rate->id,sizeof(rate->id),"%s",out->id);rate->done=out->done;rate->tick=now;}else if(now>rate->tick){double bps=(out->done-rate->done)*1000.0/(now-rate->tick);rate->speed=bps>0?(rate->speed?.5*rate->speed+.5*bps:bps):rate->speed*.7;rate->done=out->done;rate->tick=now;}if(rate->speed<1)rate->speed=0;out->speed=(!strcmp(out->state,"running")||!strcmp(out->state,"accepted"))?rate->speed:0;}
static int fetchStatusNow(Status*out){static __thread char b[1536*1024];memset(out,0,sizeof(*out));if(api("GET","/native/state",NULL,b,sizeof(b))!=200)return 0;if(json(b)<0)return 0;int ota=jget(1,"ota");if(ota){
#define OTA_STR(field) jstr(jget(ota,#field),out->ota.field,sizeof(out->ota.field))
 OTA_STR(state);OTA_STR(current);OTA_STR(latest);OTA_STR(rom);OTA_STR(repository);OTA_STR(published);OTA_STR(notes);OTA_STR(message);OTA_STR(error);
#undef OTA_STR
 out->ota.size=jint(jget(ota,"size"));out->ota.done=jint(jget(ota,"done"));out->ota.available=jbool(jget(ota,"available"));}
int cf=jget(1,"conflict");if(cf&&jt[cf].type=='{'){jstr(jget(cf,"id"),out->conflict.id,sizeof(out->conflict.id));jstr(jget(cf,"source"),out->conflict.source,sizeof(out->conflict.source));jstr(jget(cf,"dest"),out->conflict.dest,sizeof(out->conflict.dest));out->conflict.size=jint(jget(cf,"size"));out->conflict.oldSize=jint(jget(cf,"old_size"));out->conflict.canOverwrite=jbool(jget(cf,"can_overwrite"));}
out->revision=jint(jget(1,"revision"));int d=jget(1,"disk");out->total=jint(jget(d,"total"));out->free=jint(jget(d,"free"));out->available=jint(jget(d,"available"));out->readonly=jbool(jget(d,"readonly"));out->share=jbool(jget(1,"share"));out->usbMode=jbool(jget(1,"usb_only"));out->port=jint(jget(1,"port"));jstr(jget(1,"pin"),out->pin,sizeof(out->pin));int a=jget(1,"ips");out->ip[0]=0;if(a&&jt[a].count)jstr(a+1,out->ip,sizeof(out->ip));int scan=jget(1,"scan"),counts=jget(scan,"counts"),sizes=jget(scan,"bytes");for(int i=0;i<6;i++){out->counts[i]=counts?jint(counts+1+i):0;out->sizes[i]=sizes?jint(sizes+1+i):0;}out->scanDone=jbool(jget(scan,"complete"));out->files=jint(jget(scan,"files"));out->incCount=0;a=jget(1,"incoming");if(a)for(int t=a+1;t<jt[a].next&&out->incCount<20;t=jt[t].next)parseTask(t,&out->incoming[out->incCount++],1);out->taskCount=0;a=jget(1,"tasks");if(a&&jt[a].type=='[')for(int t=a+1;t<jt[a].next&&out->taskCount<80;t=jt[t].next)parseTask(t,&out->tasks[out->taskCount++],0);return 1;}
int loadPane(int pane){return loadListing(&panes[pane],0);}
static int loadListingNow(Pane*p,int folders,int order,int hidden,char*error,int errorcap){static __thread char b[512*1024];char encoded[12000],route[12500];urlEncode(p->path,encoded,sizeof(encoded));snprintf(route,sizeof(route),"/api/list?path=%s&offset=%d&sort=%s&folders=%d&hidden=%d",encoded,p->offset,order==1?"size":order==2?"type":"name",folders,hidden);int c=api("GET",route,NULL,b,sizeof(b));if(c!=200){snprintf(error,errorcap,"%s",c>0?b:"Không kết nối được bộ xử lý tệp.");return 0;}if(json(b)<0)return 0;p->total=jint(jget(1,"total"));p->bytes=jint(jget(1,"bytes"));p->hidden=jint(jget(1,"hidden"));p->count=0;int a=jget(1,"entries");if(a)for(int t=a+1;t<jt[a].next&&p->count<PAGE;t=jt[t].next){Entry*e=&p->es[p->count++];jstr(jget(t,"name"),e->name,sizeof(e->name));jstr(jget(t,"path"),e->path,sizeof(e->path));jstr(jget(t,"kind"),e->kind,sizeof(e->kind));e->size=jint(jget(t,"size"));e->modified=jint(jget(t,"modified"));e->locked=jbool(jget(t,"locked"));}if(p->cursor>=p->count)p->cursor=p->count-1;if(p->cursor<0)p->cursor=0;if(p->top>p->cursor)p->top=p->cursor;return 1;}
int fetchTrash(Trash*out,int max){static char b[200000];if(api("GET","/api/trash",NULL,b,sizeof(b))!=200||json(b)<0)return 0;int count=0;for(int t=2;t<jt[1].next&&count<max;t=jt[t].next){Trash*o=&out[count++];jstr(jget(t,"id"),o->id,sizeof(o->id));jstr(jget(t,"name"),o->name,sizeof(o->name));jstr(jget(t,"original"),o->original,sizeof(o->original));}return count;}

/* UI I/O thread: only bounded snapshots cross the mutex. No networking or
   storage operation runs under the UI lock. Stale directory results are ignored. */
typedef struct{unsigned generation;int pending,folders,order,hidden,offset,cursor,top;char path[PATHLEN];}ListQuery;
static SDL_Thread*ioThread;static SDL_mutex*ioMu;static SDL_cond*ioCond;static int ioRunning,ioStop,wantStatus,statusReady;static Status*pendingStatus;static ListQuery queries[3];static Pane*listResults[3];static unsigned resultGeneration[3];static char listErrors[3][512];static char pendingPrefs[20000];static int prefsReady;static char actionRoute[128],actionBody[4096],actionSuccess[256],actionMessage[4096];static int actionPending,actionBusy,actionDone;static char loadedPaths[3][PATHLEN];static int loadedOffsets[3];
static int paneIndex(Pane*p){return p==&panes[0]?0:p==&panes[1]?1:p==&folderPane?2:-1;}
static void writePrefs(const char*b){FILE*f=fopen("data/preferences.tmp","w");if(!f)return;fputs(b,f);fclose(f);rename("data/preferences.tmp","data/preferences.json");}
int queuePrefs(const char*b){if(!ioRunning)return 0;SDL_LockMutex(ioMu);snprintf(pendingPrefs,sizeof(pendingPrefs),"%s",b);prefsReady=1;SDL_CondSignal(ioCond);SDL_UnlockMutex(ioMu);return 1;}
int fetchStatus(void){if(ioRunning){SDL_LockMutex(ioMu);wantStatus=1;SDL_CondSignal(ioCond);SDL_UnlockMutex(ioMu);return 1;}return fetchStatusNow(&status);}
int loadListing(Pane*p,int folders){int i=paneIndex(p);if(!ioRunning||i<0){char error[512]="";int ok=loadListingNow(p,folders,sortOrder,showHidden,error,sizeof(error));if(!ok)notify(error);else if(i>=0){snprintf(loadedPaths[i],PATHLEN,"%s",p->path);loadedOffsets[i]=p->offset;}return ok;}SDL_LockMutex(ioMu);ListQuery*q=&queries[i];q->generation++;q->pending=1;q->folders=folders;q->order=sortOrder;q->hidden=showHidden;q->offset=p->offset;q->cursor=p->cursor;q->top=p->top;snprintf(q->path,PATHLEN,"%s",p->path);if(strcmp(loadedPaths[i],p->path)||loadedOffsets[i]!=p->offset)p->count=p->total=p->top=0;p->loading=1;SDL_CondSignal(ioCond);SDL_UnlockMutex(ioMu);return 1;}
int queueAction(const char*route,const char*body,const char*success){
 if(!ioRunning)return 0;
 SDL_LockMutex(ioMu);
 if(actionBusy){SDL_UnlockMutex(ioMu);return -1;}
 snprintf(actionRoute,sizeof(actionRoute),"%s",route);snprintf(actionBody,sizeof(actionBody),"%s",body);snprintf(actionSuccess,sizeof(actionSuccess),"%s",success);
 actionPending=actionBusy=1;SDL_CondSignal(ioCond);SDL_UnlockMutex(ioMu);return 1;
}
static int ioMain(void*unused){
 (void)unused;Status*next=malloc(sizeof(Status));Uint32 nextStatus=0;
 for(;;){
  int idx=-1,stop,doStatus=0,doAction=0;ListQuery query={0};char prefs[20000]="",route[128]="",body[4096]="",success[256]="";
  SDL_LockMutex(ioMu);stop=ioStop;
  if(prefsReady){snprintf(prefs,sizeof(prefs),"%s",pendingPrefs);prefsReady=0;}
  if(actionPending){doAction=1;actionPending=0;snprintf(route,sizeof(route),"%s",actionRoute);snprintf(body,sizeof(body),"%s",actionBody);snprintf(success,sizeof(success),"%s",actionSuccess);}
  Uint32 now=SDL_GetTicks();
  // An explicit refresh after a control response takes precedence over slow
  // directory listings, so a canceled row disappears as soon as it is confirmed.
  if(!doAction&&wantStatus){doStatus=1;wantStatus=0;}
  if(!doAction&&!doStatus)for(int i=0;i<3;i++)if(queries[i].pending){idx=i;query=queries[i];queries[i].pending=0;break;}
  if(!doAction&&!doStatus&&idx<0&&now>=nextStatus)doStatus=1;
  if(!stop&&!doAction&&idx<0&&!doStatus&&!prefs[0])SDL_CondWaitTimeout(ioCond,ioMu,30);
  SDL_UnlockMutex(ioMu);
  if(prefs[0])writePrefs(prefs);
  if(stop&&!doAction)break;
  if(doAction){
   char response[4096];int code=api("POST",route,body,response,sizeof(response));
   SDL_LockMutex(ioMu);snprintf(actionMessage,sizeof(actionMessage),"%s",code==200?success:code>0?response:"Bộ xử lý không phản hồi. Thao tác chưa được xác nhận.");actionBusy=0;actionDone=1;wantStatus=1;SDL_UnlockMutex(ioMu);
  }else if(idx>=0){
   Pane*p=calloc(1,sizeof(Pane));if(!p)continue;snprintf(p->path,PATHLEN,"%s",query.path);p->offset=query.offset;p->cursor=query.cursor;p->top=query.top;
   char error[512]="";loadListingNow(p,query.folders,query.order,query.hidden,error,sizeof(error));
   SDL_LockMutex(ioMu);free(listResults[idx]);listResults[idx]=p;resultGeneration[idx]=query.generation;snprintf(listErrors[idx],512,"%s",error);SDL_UnlockMutex(ioMu);
  }else if(doStatus){
   if(next&&fetchStatusNow(next)){SDL_LockMutex(ioMu);memcpy(pendingStatus,next,sizeof(Status));statusReady=1;SDL_UnlockMutex(ioMu);}nextStatus=SDL_GetTicks()+450;
  }
 }
 free(next);return 0;
}
int clientStart(void){ioMu=SDL_CreateMutex();ioCond=SDL_CreateCond();pendingStatus=calloc(1,sizeof(Status));if(!ioMu||!ioCond||!pendingStatus)return 0;ioStop=0;wantStatus=1;ioRunning=1;ioThread=SDL_CreateThread(ioMain,"nxt-file-io",NULL);if(!ioThread){ioRunning=0;return 0;}return 1;}
int clientPump(void){if(!ioRunning)return 0;int changed=0;SDL_LockMutex(ioMu);if(actionDone){notify(actionMessage);actionDone=0;changed=1;}if(statusReady){if(memcmp(&status,pendingStatus,sizeof(Status))){memcpy(&status,pendingStatus,sizeof(Status));changed=1;}statusReady=0;}for(int i=0;i<3;i++){Pane*r=listResults[i];if(!r)continue;Pane*p=i<2?&panes[i]:&folderPane;if(resultGeneration[i]==queries[i].generation&&!strcmp(p->path,r->path)&&p->offset==r->offset){int cursor=p->cursor,top=p->top;*p=*r;p->cursor=cursor<p->count?cursor:p->count?p->count-1:0;p->top=top<=p->cursor?top:p->cursor;p->loading=0;snprintf(loadedPaths[i],PATHLEN,"%s",p->path);loadedOffsets[i]=p->offset;if(listErrors[i][0])notify(listErrors[i]);changed=1;}free(r);listResults[i]=NULL;}SDL_UnlockMutex(ioMu);return changed;}
void clientStop(void){if(!ioRunning)return;SDL_LockMutex(ioMu);ioStop=1;SDL_CondSignal(ioCond);SDL_UnlockMutex(ioMu);SDL_WaitThread(ioThread,NULL);ioRunning=0;for(int i=0;i<3;i++){free(listResults[i]);listResults[i]=NULL;}free(pendingStatus);pendingStatus=NULL;SDL_DestroyCond(ioCond);SDL_DestroyMutex(ioMu);ioMu=NULL;ioCond=NULL;}
