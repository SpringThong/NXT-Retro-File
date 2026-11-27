/* SPDX-License-Identifier: MIT */
#ifndef NXT_JSON_H
#define NXT_JSON_H
#include <stdint.h>
#include <stdlib.h>
#include <string.h>
#include <stdio.h>
#include <ctype.h>
typedef struct{int start,end,next,count;char type;}JT;
static __thread JT jt[20000];static __thread int jsonTokenCount,jpos;static __thread const char*js;
static void jspace(void){while(js[jpos]&&isspace((unsigned char)js[jpos]))jpos++;}
static int jparse(void){jspace();if(jsonTokenCount>=19999)return -1;int id=++jsonTokenCount;jt[id]=(JT){.start=jpos,.type=js[jpos]};char c=js[jpos++];if(c=='{'||c=='['){jspace();while(js[jpos]&&js[jpos]!=(c=='{'?'}':']')){if(js[jpos]==','||js[jpos]==':'||isspace((unsigned char)js[jpos])){jpos++;continue;}if(jparse()<0)return -1;jt[id].count++;jspace();}if(!js[jpos])return -1;jpos++;}else if(c=='"'){jt[id].start=jpos;while(js[jpos]&&js[jpos]!='"'){if(js[jpos]=='\\'&&js[jpos+1])jpos++;jpos++;}if(!js[jpos])return -1;jt[id].end=jpos++;}else{while(js[jpos]&&strchr(",]} \t\r\n",js[jpos])==NULL)jpos++;}if(!jt[id].end)jt[id].end=jpos;jt[id].next=jsonTokenCount+1;return id;}
static int json(const char*s){js=s;jsonTokenCount=0;jpos=0;return jparse();}
static int jeq(int id,const char*s){return id>0&&jt[id].end-jt[id].start==(int)strlen(s)&&!memcmp(js+jt[id].start,s,strlen(s));}
static int jget(int id,const char*key){if(id<=0||jt[id].type!='{')return 0;for(int i=id+1;i<jt[id].next;){int value=i+1;if(jeq(i,key))return value;i=jt[value].next;}return 0;}
static int64_t jint(int id){return id>0?strtoll(js+jt[id].start,NULL,10):0;}
static int jbool(int id){return jeq(id,"true");}
static unsigned hex4(const char*s){unsigned n=0;for(int i=0;i<4;i++){int c=(unsigned char)s[i];n=n*16+(c>='0'&&c<='9'?c-'0':c>='A'&&c<='F'?c-'A'+10:c>='a'&&c<='f'?c-'a'+10:0);}return n;}
static int uencode(unsigned c,char*out){if(c<128){out[0]=c;return 1;}if(c<2048){out[0]=192|(c>>6);out[1]=128|(c&63);return 2;}if(c<65536){out[0]=224|(c>>12);out[1]=128|((c>>6)&63);out[2]=128|(c&63);return 3;}out[0]=240|(c>>18);out[1]=128|((c>>12)&63);out[2]=128|((c>>6)&63);out[3]=128|(c&63);return 4;}
static void jstr(int id,char*out,int cap){int n=0;if(id<=0){out[0]=0;return;}for(int i=jt[id].start;i<jt[id].end&&n<cap-5;i++){char c=js[i];if(c=='\\'&&i+1<jt[id].end){c=js[++i];switch(c){case 'n':c='\n';break;case 'r':c='\r';break;case 't':c='\t';break;case 'u':if(i+4<jt[id].end){unsigned cp=hex4(js+i+1);i+=4;if(cp>=0xd800&&cp<=0xdbff&&i+6<jt[id].end&&js[i+1]=='\\'&&js[i+2]=='u'){unsigned low=hex4(js+i+3);if(low>=0xdc00&&low<=0xdfff){cp=65536+((cp-0xd800)<<10)+low-0xdc00;i+=6;}}n+=uencode(cp,out+n);continue;}break;}}out[n++]=c;}out[n]=0;}
static void jq(const char*s,char*out,int cap){int n=0;out[n++]='"';for(;*s&&n<cap-8;s++){unsigned char c=*s;if(c=='"'||c=='\\'){out[n++]='\\';out[n++]=c;}else if(c<32){n+=snprintf(out+n,cap-n,"\\u%04x",c);}else out[n++]=c;}out[n++]='"';out[n]=0;}
#endif
