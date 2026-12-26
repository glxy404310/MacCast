// Windows UI thread only. AVFrame owns a reference to its decoder texture.
#include <libavutil/hwcontext.h>
#include <libavutil/hwcontext_d3d11va.h>
#include <libavutil/pixdesc.h>
typedef struct {
 HWND wnd;
 int w,h,iw,ih;
 AVBufferRef *dev_ref;
 enum AVColorSpace colorspace;
 enum AVColorRange range;
 ID3D11Device *device;
 IDXGISwapChain *swap;
 ID3D11VideoProcessorEnumerator *caps;
 ID3D11VideoProcessor *vp;
 ID3D11VideoProcessorOutputView *dst;
 UINT index;
} Renderer;
static Renderer renderer;
#define DROP(x) do{if(x){IUnknown_Release((IUnknown*)(x));x=NULL;}}while(0)
static void mc_reset_locked(void){
 Renderer *r=&renderer;
 DROP(r->dst);DROP(r->vp);DROP(r->caps);DROP(r->swap);DROP(r->device);
 // Keep the lock owner alive across a resize and until after unlock.
 *r=(Renderer){.dev_ref=r->dev_ref};
}
EXPORT void mc_reset(void){
 AVBufferRef *ref=renderer.dev_ref;
 if(ref){
  AVD3D11VADeviceContext *d=((AVHWDeviceContext*)ref->data)->hwctx;
  d->lock(d->lock_ctx);
  mc_reset_locked();
  renderer.dev_ref=NULL;
  d->unlock(d->lock_ctx);
  av_buffer_unref(&ref);
 }
 sws_free_context(&readback_sws);
}
static enum AVPixelFormat pick(AVCodecContext*ctx,const enum AVPixelFormat *fmts){
 for(const enum AVPixelFormat *f=fmts; *f!=AV_PIX_FMT_NONE;f++)if(*f==AV_PIX_FMT_D3D11)return *f;
 for(const enum AVPixelFormat *f=fmts; *f!=AV_PIX_FMT_NONE;f++){
  const AVPixFmtDescriptor *pd=av_pix_fmt_desc_get(*f);
  if(pd&&!(pd->flags&AV_PIX_FMT_FLAG_HWACCEL))return *f;
 }
 return AV_PIX_FMT_NONE;
}
static void try_hardware(AVCodecContext *av){
 if(av_hwdevice_ctx_create(&av->hw_device_ctx,AV_HWDEVICE_TYPE_D3D11VA,NULL,NULL,0)==0){
  av->get_format=pick;
  av->extra_hw_frames=4;
 }
}
#define REQUIRE(x) do{ if(FAILED(x))goto done; }while(0)
static int start_gpu(AVD3D11VADeviceContext *d,HWND wnd,int w,int h,AVFrame *f){
 Renderer *r=&renderer;
 if(r->dst&&r->wnd==wnd&&r->device==d->device&&r->w==w&&r->h==h&&r->iw==f->width&&r->ih==f->height)return 1;
 mc_reset_locked();
 IDXGIDevice *dx=NULL;IDXGIAdapter *adapter=NULL;IDXGIFactory *factory=NULL;ID3D11Texture2D *target=NULL;
 int ok=0;
 REQUIRE(ID3D11Device_QueryInterface(d->device,&IID_IDXGIDevice,(void**)&dx));
 REQUIRE(IDXGIDevice_GetAdapter(dx,&adapter));
 REQUIRE(IDXGIAdapter_GetParent(adapter,&IID_IDXGIFactory,(void**)&factory));
 DXGI_SWAP_CHAIN_DESC sd={0};
 sd.BufferDesc.Width=w;sd.BufferDesc.Height=h;sd.BufferDesc.Format=DXGI_FORMAT_B8G8R8A8_UNORM;
 sd.SampleDesc.Count=1;sd.BufferCount=2;sd.BufferUsage=DXGI_USAGE_RENDER_TARGET_OUTPUT;
 sd.OutputWindow=wnd;sd.Windowed=TRUE;sd.SwapEffect=DXGI_SWAP_EFFECT_DISCARD;
 REQUIRE(IDXGIFactory_CreateSwapChain(factory,(IUnknown*)d->device,&sd,&r->swap));
 IDXGIFactory_MakeWindowAssociation(factory,GetAncestor(wnd,GA_ROOT),DXGI_MWA_NO_ALT_ENTER);
 D3D11_VIDEO_PROCESSOR_CONTENT_DESC info={0};
 info.InputFrameFormat=D3D11_VIDEO_FRAME_FORMAT_PROGRESSIVE;
 info.InputWidth=f->width;info.InputHeight=f->height;info.OutputWidth=w;info.OutputHeight=h;
 info.InputFrameRate.Numerator=info.OutputFrameRate.Numerator=120;
 info.InputFrameRate.Denominator=info.OutputFrameRate.Denominator=1;
 info.Usage=D3D11_VIDEO_USAGE_PLAYBACK_NORMAL;
 REQUIRE(ID3D11VideoDevice_CreateVideoProcessorEnumerator(d->video_device,&info,&r->caps));
 REQUIRE(ID3D11VideoDevice_CreateVideoProcessor(d->video_device,r->caps,0,&r->vp));
 REQUIRE(IDXGISwapChain_GetBuffer(r->swap,0,&IID_ID3D11Texture2D,(void**)&target));
 D3D11_VIDEO_PROCESSOR_OUTPUT_VIEW_DESC vd={0};vd.ViewDimension=D3D11_VPOV_DIMENSION_TEXTURE2D;
 REQUIRE(ID3D11VideoDevice_CreateVideoProcessorOutputView(d->video_device,(ID3D11Resource*)target,r->caps,&vd,&r->dst));
 r->wnd=wnd;r->w=w;r->h=h;r->iw=f->width;r->ih=f->height;
 r->device=d->device;ID3D11Device_AddRef(d->device);
 double s=min((double)w/f->width,(double)h/f->height);
 int dw=(int)(s*f->width+.5),dh=(int)(s*f->height+.5);
 RECT src={0,0,f->width,f->height},dest={(w-dw)/2,(h-dh)/2,(w-dw)/2+dw,(h-dh)/2+dh};
 ID3D11VideoContext *v=d->video_context;
 ID3D11VideoContext_VideoProcessorSetStreamSourceRect(v,r->vp,0,TRUE,&src);
 ID3D11VideoContext_VideoProcessorSetStreamDestRect(v,r->vp,0,TRUE,&dest);
 ID3D11VideoContext_VideoProcessorSetStreamAutoProcessingMode(v,r->vp,0,FALSE);
 ID3D11VideoContext_VideoProcessorSetStreamFrameFormat(v,r->vp,0,D3D11_VIDEO_FRAME_FORMAT_PROGRESSIVE);
 D3D11_VIDEO_COLOR black={0};black.RGBA.A=1;
 ID3D11VideoContext_VideoProcessorSetOutputBackgroundColor(v,r->vp,FALSE,&black);
 r->colorspace=AVCOL_SPC_NB;
 r->range=AVCOL_RANGE_NB;
 ok=1;
done:
 DROP(target);DROP(factory);DROP(adapter);DROP(dx);
 return ok;
}
static int present_gpu(AVFrame*f,HWND wnd,int w,int h){
 if(!f||!f->hw_frames_ctx||!wnd||w<=0||h<=0)return 0;
 AVHWFramesContext *frames=(AVHWFramesContext*)f->hw_frames_ctx->data;
 AVD3D11VADeviceContext *d=(AVD3D11VADeviceContext*)frames->device_ctx->hwctx;
 if(!d||!d->video_device||!d->video_context)return 0;
 Renderer *r=&renderer;
 // Drop the previous device under its own lock before acquiring the new one.
 if(r->dev_ref && (r->device!=d->device || r->dev_ref->data!=frames->device_ref->data))mc_reset();
 if(!r->dev_ref && !(r->dev_ref=av_buffer_ref(frames->device_ref)))return 0;
 ID3D11VideoProcessorInputView *src=NULL;
 int ok=0;
 d->lock(d->lock_ctx);
 if(!start_gpu(d,wnd,w,h,f))goto done;
 if(r->colorspace!=f->colorspace || r->range!=f->color_range){
  D3D11_VIDEO_PROCESSOR_COLOR_SPACE cs={0};
  cs.YCbCr_Matrix=f->colorspace!=AVCOL_SPC_SMPTE170M;
  cs.Nominal_Range=f->color_range==AVCOL_RANGE_JPEG?2:1;
  ID3D11VideoContext_VideoProcessorSetStreamColorSpace(d->video_context,r->vp,0,&cs);
  r->colorspace=f->colorspace;
  r->range=f->color_range;
 }
 D3D11_VIDEO_PROCESSOR_INPUT_VIEW_DESC iv={0};
 iv.ViewDimension=D3D11_VPIV_DIMENSION_TEXTURE2D;iv.Texture2D.ArraySlice=(UINT)(uintptr_t)f->data[1];
 REQUIRE(ID3D11VideoDevice_CreateVideoProcessorInputView(d->video_device,(ID3D11Resource*)f->data[0],r->caps,&iv,&src));
 D3D11_VIDEO_PROCESSOR_STREAM stream={0};stream.Enable=TRUE;stream.pInputSurface=src;
 REQUIRE(ID3D11VideoContext_VideoProcessorBlt(d->video_context,r->vp,r->dst,r->index++,1,&stream));
 REQUIRE(IDXGISwapChain_Present(r->swap,0,0));
 ok=1;
done:
 DROP(src);
 if(!ok)mc_reset_locked();
 d->unlock(d->lock_ctx);
 if(!ok)av_buffer_unref(&r->dev_ref);
 return ok;
}
