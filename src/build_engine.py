# Python 3, run from parent with UxPlay-master and MSYS2 ucrt64 alongside src
import os,sys,shutil,subprocess as sp
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path as P
U=P('ucrt64').resolve()
os.environ['PATH']=str(U/'bin')+os.pathsep+os.environ['PATH']
root=P('UxPlay-master')
out=P('obj')
out.mkdir(exist_ok=True)
def patch(name,pairs):
 s=(root/name).read_text(encoding='utf8')
 for a,b in pairs:
  assert a in s,a
  s=s.replace(a,b,1)
 p=out/P(name).name
 p.write_text(s,encoding='utf8')
# Native child of the WinForms host. GStreamer may only subclass a local HWND.
patch('uxplay.cpp',[
('    std::vector<char> server_hw_addr;',r'''
    auto parent=getenv("MC_PARENT");
    if(parent) {
        HWND host=(HWND)(uintptr_t)strtoull(parent,NULL,10);
        std::thread([host] {
            SetThreadDpiAwarenessContext(DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2);
            RECT r={}; GetClientRect(host,&r);
            WNDCLASSW wc={};wc.lpfnWndProc=mcProc;wc.hInstance=GetModuleHandle(NULL);
            wc.lpszClassName=L"MacCastSurface";wc.style=CS_HREDRAW|CS_VREDRAW;
            RegisterClassW(&wc);
            HWND child=CreateWindowExW(0,wc.lpszClassName,L"",WS_CHILD|WS_VISIBLE|WS_DISABLED|WS_CLIPCHILDREN,
                0,0,r.right,r.bottom,host,0,GetModuleHandle(NULL),NULL);
            if(!child) ExitProcess(81);
            mcWindow.store(child);
            video_renderer_set_window_handle((uintptr_t)child);
            printf("MC:HOST\n");fflush(stdout);
            SetTimer(child,1,80,NULL);
            MSG m;
            while(GetMessage(&m,NULL,0,0)>0) {
                if(m.message==WM_TIMER) {
                    RECT q={};
                    if(!GetClientRect(host,&q)) ExitProcess(0);
                    if(q.right!=r.right || q.bottom!=r.bottom) {
                        r=q; MoveWindow(child,0,0,r.right,r.bottom,TRUE);
                    }
                }
                TranslateMessage(&m); DispatchMessage(&m);
            }
        }).detach();
    }
    if(getenv("MC_PATTERN")){
        gst_init(NULL,NULL);
        const char *test=getenv("MC_TEST_H264")?
         "filesrc location=test1080.h264 ! h264parse ! avdec_h264 ! videoconvert ! videoscale ! identity sync=true ! appsink name=appsink_h264":
         "videotestsrc is-live=true ! video/x-raw,width=1920,height=1080,framerate=30/1 ! videoconvert ! appsink name=appsink_h264";
        GstElement *p=gst_parse_launch(test,nullptr);
        Sleep(250);
        mcAttach(p);
        printf("MC:VIDEO 1920 1080 0 0 1920 1080\n"); fflush(stdout);
        gst_element_set_state(p,GST_STATE_PLAYING);
        for(int i=0;i<25;i++){
            Sleep(300);
            RECT r={};GetClientRect((HWND)mc_child,&r);
            fprintf(stderr,"MC test decoded=%u painted=%u child=%ldx%ld\n",mcSequence.load(),mcPaints.load(),r.right,r.bottom);
            fflush(stderr);
        }
        return 0;
    }
    std::vector<char> server_hw_addr;'''),
('    int margin = 10;',r'''    printf("MC:PIN %s\n",pin); fflush(stdout);
    int margin = 10;'''),
('    geom.width_source = (int) width_source;',r'''    printf("MC:VIDEO %u %u %u %u %u %u\n",width_source,height_source,x_offset,y_offset,width,height); fflush(stdout);
    geom.width_source = (int) width_source;'''),
('    reconnect:',r'''    printf("MC:READY\n");fflush(stdout);
    reconnect:'''),
('    if (open_connections == 0) {',r'''    if (open_connections == 0) {
        mcReset();
        printf("MC:END\n"); fflush(stdout);'''),
('#include <vector>','#include <vector>\n#include <thread>\n#include <algorithm>\n#include "../src/software.h"\n#include <gst/video/videooverlay.h>\nstatic uintptr_t mc_child;\nextern "C" void mc_test_sink(GstElement*p);'),
('video_renderer_set_window_handle((uintptr_t)child);','mc_child=(uintptr_t)child;video_renderer_set_window_handle(mc_child);')
])
patch('lib/raop_rtp_mirror.c',[
('#include "raop_rtp_mirror.h"', '#include "raop_rtp_mirror.h"\nextern void mcReset(void);'),
('    int ret = netutils_parse_address(family, remote,',r'''    printf("MC:PEER %s\n",remote);fflush(stdout);
    int ret = netutils_parse_address(family, remote,'''),
('                stream_fd = -1;',r'''                mcReset();
                printf("MC:END\n");fflush(stdout);
                stream_fd = -1;'''),
('        CLOSESOCKET(stream_fd);',r'''        mcReset();
        printf("MC:END\n");fflush(stdout);
        CLOSESOCKET(stream_fd);''')])
patch('renderers/video_renderer.c',[
('static uintptr_t external_window_handle = 0;', '#include <stdio.h>\nextern void mcAttach(GstElement*);\nstatic uintptr_t external_window_handle = 0;'),
('            GstClock *clock = gst_system_clock_obtain();','            mcAttach(renderer_type[i]->pipeline);\n            GstClock *clock = gst_system_clock_obtain();'),
('            first_packet = false;', r'''            printf("MC:DATA\n");fflush(stdout);
            first_packet = false;'''),
('void video_renderer_pause() {', r'''void video_renderer_pause() {
    printf("MC:PAUSE\n");fflush(stdout);'''),
('void video_renderer_resume() {', r'''void video_renderer_resume() {
    printf("MC:RESUME\n");fflush(stdout);'''),
('    case GST_MESSAGE_ERROR:', r'''    case GST_MESSAGE_ERROR:
        printf("MC:ERROR\n");fflush(stdout);''')])
incs=[root,root/'lib',root/'lib/llhttp',root/'lib/playfair',root/'lib/fairplay_v2',root/'lib/mdnsd',root/'renderers',U/'include/gstreamer-1.0',U/'include/glib-2.0',U/'lib/glib-2.0/include']
files=[p for p in root.rglob('*.c') if p.parent.name!='dns_sd' and p.name not in ('raop_rtp_mirror.c','video_renderer.c')]+[out/'video_renderer.c',out/'raop_rtp_mirror.c',out/'uxplay.cpp']
def compile(p):
 o=out/(p.stem+'.o')
 if o.exists() and o.stat().st_mtime>p.stat().st_mtime:return str(o)
 cpp=p.suffix=='.cpp'
 args=['g++' if cpp else 'gcc','-std=gnu++17' if cpp else '-std=gnu11','-O2','-DPLIST_210','-DPLIST_230','-DNOHOLD','-D_WIN32_WINNT=0x0A00','-D_FILE_OFFSET_BITS=64']+['-I'+str(q) for q in incs]
 r=sp.run(args+['-c',str(p),'-o',str(o)],capture_output=True)
 if r.returncode:print(r.stderr.decode(errors='replace')[:1600],flush=True);return ''
 return str(o)
with ThreadPoolExecutor(7) as t:objs=list(t.map(compile,files))
if not all(objs):sys.exit(1)
sp.run(['g++','-s','-o','obj/uxplay.exe']+objs+'-lgdi32 -lgstvideo-1.0 -lgstapp-1.0 -lgstbase-1.0 -lgstreamer-1.0 -lgobject-2.0 -lglib-2.0 -lplist-2.0 -lcrypto -lpthread -lwsock32 -liphlpapi -lws2_32 -lwinmm -lz'.split(),check=True)
