#define COBJMACROS
#include <windows.h>
#include <stdint.h>
#include <stdlib.h>
#include <libavcodec/avcodec.h>
#include <libavutil/imgutils.h>
#include <libswscale/swscale.h>
#define EXPORT __declspec(dllexport)
typedef struct {AVCodecContext *av; AVFrame *frame,*next; AVPacket *pkt; SwsContext *sws; int kind;} MC;
static SwsContext *readback_sws; // mc_draw and mc_reset run on the UI thread.
#include "gpu.h"
typedef struct {BITMAPINFO info; uint8_t *rgb;AVFrame *surface;} Image;
EXPORT void mc_free(MC *mc){
 if(!mc)return;
 sws_free_context(&mc->sws);avcodec_free_context(&mc->av);
 av_frame_free(&mc->frame);av_frame_free(&mc->next);av_packet_free(&mc->pkt);free(mc);
}
EXPORT MC *mc_open(int codec){
 const AVCodec *dec=avcodec_find_decoder(codec=='H'?AV_CODEC_ID_H264:codec=='X'?AV_CODEC_ID_HEVC:AV_CODEC_ID_MJPEG);
 if(!dec)return NULL;
 MC *m=calloc(1,sizeof(*m));if(!m)return NULL;
 m->av=avcodec_alloc_context3(dec);m->frame=av_frame_alloc();m->pkt=av_packet_alloc();m->kind=codec;
 m->next=av_frame_alloc();
 if(!m->av||!m->pkt||!m->frame||!m->next){mc_free(m);return NULL;}
 if(codec=='H'||codec=='X')try_hardware(m->av);
 m->av->max_pixels=4096*4096;
 m->av->flags|=AV_CODEC_FLAG_LOW_DELAY;
 m->av->thread_count=4;m->av->thread_type=FF_THREAD_SLICE;
 if(avcodec_open2(m->av,dec,NULL)<0){mc_free(m);return NULL;}
 return m;
}
EXPORT void mc_release(Image *im){if(im){av_frame_free(&im->surface);av_free(im->rgb);free(im);}}
static Image *convert(AVFrame*f,SwsContext **sws,int jpeg){
 int w=f->width,h=f->height;
 int format=f->format;
 if(format==AV_PIX_FMT_YUVJ420P)format=AV_PIX_FMT_YUV420P;
 if(format==AV_PIX_FMT_YUVJ422P)format=AV_PIX_FMT_YUV422P;
 if(format==AV_PIX_FMT_YUVJ444P)format=AV_PIX_FMT_YUV444P;
 *sws=sws_getCachedContext(*sws,w,h,format,w,h,AV_PIX_FMT_BGRA,SWS_BILINEAR,NULL,NULL,NULL);
 if(!*sws)return NULL;
 const int *matrix=sws_getCoefficients(f->colorspace==AVCOL_SPC_BT709?SWS_CS_ITU709:SWS_CS_DEFAULT);
 sws_setColorspaceDetails(*sws,matrix,f->color_range==AVCOL_RANGE_JPEG||jpeg,matrix,1,0,65536,65536);
 Image *im=calloc(1,sizeof(Image));if(!im)return NULL;
 im->rgb=av_malloc((size_t)w*h*4+AV_INPUT_BUFFER_PADDING_SIZE);
 if(!im->rgb){free(im);return NULL;}
 uint8_t *arr[4]={im->rgb,NULL,NULL,NULL};int pitch[4]={w*4,0,0,0};
 if(sws_scale(*sws,(const uint8_t*const*)f->data,f->linesize,0,h,arr,pitch)!=h){mc_release(im);return NULL;}
 BITMAPINFOHEADER *b=&im->info.bmiHeader;
 b->biSize=sizeof(*b);b->biWidth=w;b->biHeight=-h;b->biPlanes=1;b->biBitCount=32;b->biCompression=BI_RGB;
 
 return im;
}
static int drain_frames(MC *m){
 for(;;){
  AVFrame *next=m->next;
  int ret=avcodec_receive_frame(m->av,next);
  if(ret==AVERROR(EAGAIN))return 0;
  if(ret<0)return ret;
  if(next->width<2||next->height<2||next->width>4096||next->height>4096){
   av_frame_unref(next);
   return AVERROR_INVALIDDATA;
  }
  av_frame_unref(m->frame);
  av_frame_move_ref(m->frame,next);
 }
}
EXPORT Image *mc_next(MC*m,const unsigned char* bytes,int size,int *width,int *height){
 if(!m||size<=0||size>(8<<20))return NULL;
 AVPacket *p=m->pkt;AVFrame *f=m->frame;
 av_packet_unref(p);av_frame_unref(f);
 if(av_new_packet(p,size)<0)return NULL;
 memcpy(p->data,bytes,size);
 int ret=avcodec_send_packet(m->av,p);
 if(ret==AVERROR(EAGAIN)){
  ret=drain_frames(m);
  if(ret>=0)ret=avcodec_send_packet(m->av,p);
 }
 av_packet_unref(p);
 if(ret<0||drain_frames(m)<0||!f->width)return NULL;
 *width=f->width;*height=f->height;
 if(f->format==AV_PIX_FMT_D3D11){
  Image *im=calloc(1,sizeof(Image));
  if(im&&!(im->surface=av_frame_clone(f))){free(im);return NULL;}
  return im;
 }
 return convert(f,&m->sws,m->kind=='V');
}
EXPORT int mc_hw(Image*im){return im&&im->surface;}
EXPORT int mc_present(Image*im,HWND wnd,int w,int h){
 return im&&present_gpu(im->surface,wnd,w,h);
}
EXPORT int mc_draw(Image* im,HDC dc,int cw,int ch){
 if(!im||!dc||cw<1||ch<1)return 0;
 if(im->surface){
  AVFrame *readback=av_frame_alloc();Image *copy=NULL;
  if(readback&&av_hwframe_transfer_data(readback,im->surface,0)>=0){
   readback->colorspace=im->surface->colorspace;readback->color_range=im->surface->color_range;
   copy=convert(readback,&readback_sws,0);
  }
  int result=copy?mc_draw(copy,dc,cw,ch):0;
  mc_release(copy);av_frame_free(&readback);
  return result;
 }
 int iw=im->info.bmiHeader.biWidth,ih=-im->info.bmiHeader.biHeight;
 double s=min((double)cw/iw,(double)ch/ih);
 int w=(int)(s*iw+0.5),h=(int)(s*ih+0.5),x=(cw-w)/2,y=(ch-h)/2;
 HBRUSH black=(HBRUSH)GetStockObject(BLACK_BRUSH);
 RECT borders[]={{0,0,cw,y},{0,y+h,cw,ch},{0,y,x,y+h},{x+w,y,cw,y+h}};
 for(int i=0;i<4;i++)if(!IsRectEmpty(&borders[i]))FillRect(dc,&borders[i],black);
 int mode=SetStretchBltMode(dc,(w<iw||h<ih)?HALFTONE:COLORONCOLOR);
 int n=StretchDIBits(dc,x,y,w,h,0,0,iw,ih,im->rgb,&im->info,DIB_RGB_COLORS,SRCCOPY);
 SetStretchBltMode(dc,mode);return n>0;
}
