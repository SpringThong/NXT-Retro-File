/* SPDX-License-Identifier: MIT */
#ifndef NXT_DOCUMENT_API_H
#define NXT_DOCUMENT_API_H
#include <stdint.h>
typedef struct {int pages,reflow;}NXTDocInfo;
typedef struct {int width,height,stride;uint32_t*pixels;}NXTDocPixels;
typedef struct {
 unsigned abi;
 void*(*open)(const char*file,const char*format,int textSize,NXTDocInfo*info,char*error,int errorCap);
 int(*render)(void*doc,int page,int maxWidth,int maxHeight,float zoom,NXTDocPixels*out,char*error,int errorCap);
 int(*layout)(void*doc,int textSize,NXTDocInfo*info,char*error,int errorCap);
 void(*abort)(void*doc);
 void(*freePixels)(NXTDocPixels*);
 void(*close)(void*doc);
}NXTDocAPI;
#endif
