/* SPDX-License-Identifier: MIT */
#ifndef NXT_APP_H
#define NXT_APP_H
#include <SDL.h>
#include <stdint.h>
#define W 640
#define H 480
#ifdef NXT_SMART_PRO_S
#define PIXEL_W 1280
#define PIXEL_H 720
#define SCALE 1.5
#define SCALE_X 2.0
#define DEVICE_NAME "TrimUI Smart Pro S"
#define DEVICE_KEY "smartpros"
#define DOC_X 32
#define DOC_Y 123
#define DOC_W 1216
#define DOC_H 519
#else
#define PIXEL_W 1024
#define PIXEL_H 768
#define SCALE 1.6
#define SCALE_X SCALE
#define DEVICE_NAME "TrimUI Brick Pro"
#define DEVICE_KEY "brickpro"
#define DOC_X 26
#define DOC_Y 131
#define DOC_W 973
#define DOC_H 555
#endif
#define PAGE 128
#define PATHLEN 4096
#define NAMECAP 768
#define VERSION "1.9"
typedef struct{char name[NAMECAP],path[PATHLEN],kind[20];int64_t size;int64_t modified;int locked;}Entry;
typedef struct{char path[PATHLEN];Entry es[PAGE];int count,total,offset,cursor,top,loading,hidden;int64_t bytes;}Pane;
typedef struct{char id[80],name[NAMECAP],detail[PATHLEN],state[32],error[256],dest[PATHLEN];int64_t total,done,started;int upload,directory,skipped;double speed;}Task;
typedef struct{char id[80],name[NAMECAP],original[PATHLEN];}Trash;
typedef struct{char state[32],current[40],latest[40],rom[48],repository[180],published[64],notes[131080],message[768],error[768];int64_t size,done;int available;}OTAState;
typedef struct{char id[80],source[PATHLEN],dest[PATHLEN];int64_t size,oldSize;int canOverwrite;}FileConflict;
typedef struct{FileConflict conflict;OTAState ota;uint64_t total,free,available;int64_t revision;int readonly,share,usbMode;char pin[12],ip[64];int port;int64_t counts[6],sizes[6],files;int scanDone;Task incoming[20],tasks[80];int incCount,taskCount;}Status;
enum{HOME,FILES,SHARE,TASKS,NXT,PREFS};
enum{NONE,UP,DOWN,LEFT,RIGHT,OK,BACK,SELECTFILE,OPTIONS,PREVVIEW,NEXTVIEW,SWITCHPANE,SHOWTASKS,SETTINGS};
enum{M_NONE,M_INFO,M_OPTIONS,M_COPY,M_RENAME,M_MKDIR,M_RECEIVE,M_DELETE,M_TRASH,M_SETTINGS,M_EXIT,M_KEYBOARD,M_DEST,M_ZIP,M_FOLDER,M_INSTALL,M_BACKUPS,M_ROLLBACK,M_ARCHIVE_OPTIONS,M_PERMANENT,M_TASK,M_OTA,M_OTA_CONFIRM,M_ABOUT,M_USB,M_CONFLICT};
typedef struct{int type,cursor;char title[256],body[6000],input[NAMECAP];int backType,mode,fromBasket,destChoice;char receiveID[80];Entry file;}Modal;
void presentConflict(void);
int systemPath(const char*path);int operationsSystem(void);
int queueAction(const char*route,const char*body,const char*success);
extern Pane panes[2];extern Status status;extern int view,activePane,dark,split,sortOrder,showHidden,running;
extern Entry selected[128],basket[128];extern int selectedCount,basketCount;extern Modal modal;
extern char toastText[512];extern Uint32 toastUntil;
extern SDL_Surface*canvas;
extern int navFocus,navIndex,fontLarge,settingsCursor;
extern Pane folderPane;extern int pickerTyping;
void pickFolder(const char*initial);void pickerResume(void);void pickerCancel(void);int featuresAction(int a);void installPreview(const Entry*e);void showBackups(void);
void chooseExtract(const Entry*e);void openPreview(const Entry*e);void closePreview(void);int previewActive(void);int previewAnimated(void);int previewFrameDue(void);void drawPreview(void);
int bookOpen(const char*,const char*,int);void bookClose(void);void bookShutdown(void);int bookPump(void);void bookAction(int);void bookDraw(void);int bookBusy(void);int bookPages(void);int bookPage(void);const char*bookError(void);
int levelGet(void);int levelStep(int direction);void levelPump(void);void levelStop(void);
int otaNotesCount(void);int activeTasks(void);int fileRows(void);int loadListing(Pane*p,int folders);
typedef struct{char name[NAMECAP],version[128],previous[128],path[PATHLEN];int files,existing,hashes;int64_t bytes;}InstallTarget;
typedef struct{char id[80];InstallTarget targets[8];int count,needsConfirm,confirmed;int64_t required;}InstallView;
extern InstallView installView;
typedef struct{char id[80],name[NAMECAP],version[128],current[128],path[PATHLEN];}AppBackup;
extern AppBackup backups[64];extern int backupCount;

int clientStart(void);void clientStop(void);int clientPump(void);int queuePrefs(const char*b);
int api(const char*method,const char*route,const char*body,char*out,int cap);
int fetchStatus(void);int loadPane(int pane);void notify(const char*msg);void act(int action);void draw(void);void savePrefs(void);int utf8Pop(char*s);int hasSelected(const char*p);void formatBytes(uint64_t n,char*out,int cap);
void rounded(int x,int y,int w,int h,int r,Uint32 color);void text(int x,int y,const char*s,int size,int bold,Uint32 color,int maxw);int twidth(const char*s,int size,int bold);void icon(int n,int x,int y,int size,Uint32 color);void line(int x,int y,int w,Uint32 c);int drawInit(void);void drawQuit(void);void setPalette(void);
#endif
