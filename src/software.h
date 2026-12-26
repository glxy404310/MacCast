#include <winsock2.h>
#include <windows.h>
#include <gst/app/gstappsink.h>
#include <gst/video/video.h>
#include <mutex>
#include <atomic>
static std::mutex mcGuard;
static GstSample *mcLast=nullptr;
static std::atomic<HWND> mcWindow{nullptr};
static std::atomic<unsigned> mcSequence{0},mcPaints{0};
static std::atomic<bool> mcRequested{false};
extern "C" void mcReset(void) {
    std::lock_guard<std::mutex> lk(mcGuard);
    if(mcLast) gst_sample_unref(mcLast);
    mcLast=nullptr;mcSequence=0;mcPaints=0;mcRequested=false;
}
static GstFlowReturn mcSample(GstAppSink *sink,gpointer) {
    GstSample *s=gst_app_sink_pull_sample(sink);
    if(!s)return GST_FLOW_EOS;
    {
        std::lock_guard<std::mutex> lk(mcGuard);
        if(mcLast)gst_sample_unref(mcLast);
        mcLast=s;
    }
    if(++mcSequence==1){printf("MC:DECODE\n");fflush(stdout);}
    HWND w=mcWindow.load();
    if(w&&!mcRequested.exchange(true))PostMessage(w,WM_APP+49,0,0);
    return GST_FLOW_OK;
}
extern "C" void mcAttach(GstElement *pipeline) {
    GstElement *sink=gst_bin_get_by_name(GST_BIN(pipeline),"appsink_h264");
    if(!sink)return;
    mcReset();
    GstCaps *caps=gst_caps_from_string("video/x-raw,format=BGRx");
    gst_app_sink_set_caps(GST_APP_SINK(sink),caps);
    gst_caps_unref(caps);
    g_object_set(sink,"emit-signals",TRUE,"max-buffers",(guint)2,"drop",TRUE,"sync",FALSE,"enable-last-sample",FALSE,NULL);
    g_signal_connect(sink,"new-sample",G_CALLBACK(mcSample),NULL);
    gst_object_unref(sink);
}
static LRESULT CALLBACK mcProc(HWND window,UINT msg,WPARAM wp,LPARAM lp){
    if(msg==WM_APP+49){mcRequested=false;InvalidateRect(window,NULL,FALSE);return 0;}
    if(msg==WM_ERASEBKGND)return 1;
    if(msg!=WM_PAINT)return DefWindowProcW(window,msg,wp,lp);
    PAINTSTRUCT ps; HDC dc=BeginPaint(window,&ps);
    RECT r;GetClientRect(window,&r);
    GstSample *s=nullptr;
    {std::lock_guard<std::mutex> lk(mcGuard);if(mcLast)s=gst_sample_ref(mcLast);}
    GstVideoInfo info; GstVideoFrame f;
    if(s&&r.right>0&&r.bottom>0&&gst_video_info_from_caps(&info,gst_sample_get_caps(s))&&gst_video_frame_map(&f,&info,gst_sample_get_buffer(s),GST_MAP_READ)){
        int width=GST_VIDEO_FRAME_WIDTH(&f),height=GST_VIDEO_FRAME_HEIGHT(&f),stride=GST_VIDEO_FRAME_PLANE_STRIDE(&f,0);
        double scale=std::min((double)r.right/width,(double)r.bottom/height);
        int w=(int)(scale*width+0.5),h=(int)(scale*height+0.5),x=(r.right-w)/2,y=(r.bottom-h)/2;
        BITMAPINFO bi={};bi.bmiHeader.biSize=sizeof(BITMAPINFOHEADER);
        bi.bmiHeader.biWidth=stride/4;bi.bmiHeader.biHeight=-height;
        bi.bmiHeader.biPlanes=1;bi.bmiHeader.biBitCount=32;bi.bmiHeader.biCompression=BI_RGB;
        HBRUSH black=(HBRUSH)GetStockObject(BLACK_BRUSH);
        RECT margins[]={{0,0,r.right,y},{0,y+h,r.right,r.bottom},{0,y,x,y+h},{x+w,y,r.right,y+h}};
        for(auto &m:margins)FillRect(dc,&m,black);
        SetStretchBltMode(dc,COLORONCOLOR);
        int lines=StretchDIBits(dc,x,y,w,h,0,0,width,height,GST_VIDEO_FRAME_PLANE_DATA(&f,0),&bi,DIB_RGB_COLORS,SRCCOPY);
        if(lines>0){
            unsigned paints=++mcPaints;
            if(paints==1||paints%60==0){
                printf("MC:FRAME %d %d %u\n",width,height,paints);fflush(stdout);
            }
        }
        gst_video_frame_unmap(&f);
    }else FillRect(dc,&r,(HBRUSH)GetStockObject(BLACK_BRUSH));
    if(s)gst_sample_unref(s);
    EndPaint(window,&ps);
    return 0;
}
