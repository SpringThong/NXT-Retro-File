/* SPDX-License-Identifier: MIT */
/* Stock ROM: the device has one volume level, 0..20, owned by the firmware and
   shared with the launcher. This reads it and asks for changes the way the
   launcher does; the preview then plays at full scale and has no level of its
   own. Other ROMs have no such table and keep the preview's own volume. */
#define _GNU_SOURCE
#include "app.h"
#include <errno.h>
#include <fcntl.h>
#include <spawn.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/ipc.h>
#include <sys/shm.h>
#include <sys/wait.h>
#include <unistd.h>
#define TABLE_KEY 0x4E4F4D4B
#define TABLE_BYTES 84
#define LEVEL_MAX 20
#define SLOT_VOLUME 0
#define SLOT_MUTE 3
#define REQUEST "/tmp/system/set_volume"
#define REQUEST_TEMP "/tmp/.nxt-file-volume"
#define TOAST "/usr/trimui/osd/show_volume_msg.sh"
extern char**environ;
static const int*table;
static int target=-1,queued,toastLevel=-1;static Uint32 deadline;static pid_t toastPid;

static int tableID(void){
 int id=shmget(TABLE_KEY,TABLE_BYTES,0);struct shmid_ds meta;
 return id>=0&&!shmctl(id,IPC_STAT,&meta)&&meta.shm_segsz>=TABLE_BYTES?id:-1;
}
static int attach(void){
 if(table)return 1;
 const char*rom=getenv("NXT_FILE_ROM");if(!rom||strcmp(rom,"Stock"))return 0;
 int id=tableID();if(id<0)return 0;
 void*p=shmat(id,NULL,SHM_RDONLY);if(p==(void*)-1)return 0;
 table=p;return 1;
}
/* The one value written here directly, as the launcher does before a level above 0. */
static void clearMute(void){
 if(!__atomic_load_n(table+SLOT_MUTE,__ATOMIC_ACQUIRE))return;
 int id=tableID();if(id<0)return;
 int*p=shmat(id,NULL,0);if(p==(void*)-1)return;
 __atomic_store_n(p+SLOT_MUTE,0,__ATOMIC_RELEASE);shmdt(p);
}
/* The service reads the request, applies it, then removes it, every 200 ms.
   A complete file is moved into place so it never reads half a number. */
static int submit(int level){
 char text[16];int n=snprintf(text,sizeof(text),"%d\n",level);
 int fd=open(REQUEST_TEMP,O_WRONLY|O_CREAT|O_TRUNC|O_CLOEXEC|O_NOFOLLOW,0644);if(fd<0)return 0;
 int ok=write(fd,text,n)==n;if(close(fd))ok=0;
 if(ok&&!rename(REQUEST_TEMP,REQUEST))return 1;
 unlink(REQUEST_TEMP);return 0;
}
int levelGet(void){
 if(!attach())return -1;
 int now=__atomic_load_n(table+SLOT_VOLUME,__ATOMIC_ACQUIRE);
 if(target>=0){
  if(!queued&&(now==target||SDL_TICKS_PASSED(SDL_GetTicks(),deadline)))target=-1;
  else return target;
 }
 return now>=0&&now<=LEVEL_MAX?now:-1;
}
int levelStep(int direction){
 int level=levelGet();if(level<0)return 0;
 int next=level+(direction>0?1:-1);if(next<0)next=0;if(next>LEVEL_MAX)next=LEVEL_MAX;
 if(next!=level||(next>0&&__atomic_load_n(table+SLOT_MUTE,__ATOMIC_ACQUIRE))){
  if(next>0)clearMute();
  if(!queued)deadline=SDL_GetTicks()+3000;
  target=next;queued=1;
 }
 toastLevel=next;levelPump();return 1;
}
/* Called by the main loop. A request still waiting for the service is never
   replaced: the newest level is sent once that one is gone. */
void levelPump(void){
 if(toastPid>0&&waitpid(toastPid,NULL,WNOHANG))toastPid=0;
 if(queued){
  if(access(REQUEST,F_OK)){
   queued=0;if(submit(target))deadline=SDL_GetTicks()+1000;else target=-1;
  }else if(SDL_TICKS_PASSED(SDL_GetTicks(),deadline)){queued=0;target=-1;}
 }
 if(toastLevel>=0&&toastPid<=0){
  char number[16];snprintf(number,sizeof(number),"%d",toastLevel);toastLevel=-1;
  char*args[]={(char*)TOAST,number,NULL};
  if(posix_spawn(&toastPid,TOAST,NULL,NULL,args,environ))toastPid=0;
 }
}
void levelStop(void){
 for(int i=0;i<40&&queued;i++){levelPump();if(queued)SDL_Delay(10);}
 if(table){shmdt((void*)table);table=NULL;}
}
