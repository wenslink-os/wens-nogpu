/*
 * wens-d3d11demo: minimal Direct3D 11 load generator for testing wens-nogpu
 * (DXVK on lavapipe). Draws N triangles per frame, generated entirely in the
 * vertex shader, for a fixed time. Shows live FPS and the active adapter in
 * the title bar and writes wens-d3d11demo-result.txt next to the executable.
 *
 * Usage: wens-d3d11demo.exe [seconds=20] [triangles=200000] [width=1280] [height=720]
 * A lower width/height renders fewer pixels; combine with an upscaler (Magpie)
 * to compare native vs upscaled frame rates.
 * Build: x86_64-w64-mingw32-gcc -O2 -Wall -Wextra -mwindows d3d11demo.c -ld3d11 -ldxgi -luuid -o wens-d3d11demo.exe
 * Shaders are compiled at runtime with d3dcompiler_47.dll (part of Windows 10/11).
 * License: Apache-2.0 (part of wens-nogpu).
 */
#define COBJMACROS
#define WIN32_LEAN_AND_MEAN
#include <windows.h>
#include <d3d11.h>
#include <dxgi.h>
#include <d3dcompiler.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

static volatile int g_running = 1;

static LRESULT CALLBACK wndproc(HWND h, UINT m, WPARAM w, LPARAM l) {
    if (m == WM_CLOSE || (m == WM_KEYDOWN && w == VK_ESCAPE)) { g_running = 0; return 0; }
    if (m == WM_DESTROY) { g_running = 0; PostQuitMessage(0); return 0; }
    return DefWindowProcA(h, m, w, l);
}

static const char *kShader =
    "cbuffer C : register(b0) { float t; float n; float2 pad; };\n"
    "struct V { float4 p : SV_Position; float3 c : COLOR; };\n"
    "V vs(uint id : SV_VertexID) {\n"
    "  uint tri = id / 3; uint k = id % 3;\n"
    "  float a = tri * 0.618034;\n"
    "  float r = 0.1 + 0.85 * frac(tri / 997.0);\n"
    "  float ang = a + t * (0.3 + 0.7 * frac(tri / 389.0));\n"
    "  float2 c = r * float2(cos(ang), sin(ang));\n"
    "  float s = 0.012;\n"
    "  float2 o = k == 0 ? float2(-s, -s) : (k == 1 ? float2(s, -s) : float2(0, s));\n"
    "  V v; v.p = float4((c + o) * float2(0.5625, 1.0), frac(tri / n), 1);\n"
    "  v.c = float3(0.5 + 0.5 * cos(a), 0.5 + 0.5 * sin(a * 0.7), 0.6 + 0.4 * k / 2.0);\n"
    "  return v; }\n"
    "float4 ps(V v) : SV_Target { return float4(v.c, 1); }\n";

typedef HRESULT (WINAPI *compile_fn)(LPCVOID, SIZE_T, LPCSTR, const D3D_SHADER_MACRO *, ID3DInclude *,
                                     LPCSTR, LPCSTR, UINT, UINT, ID3DBlob **, ID3DBlob **);

static int fail(HWND hwnd, const char *what, HRESULT hr) {
    char msg[256];
    snprintf(msg, sizeof(msg), "%s failed (HRESULT 0x%08lX)", what, (unsigned long)hr);
    MessageBoxA(hwnd, msg, "wens-d3d11demo", MB_ICONERROR);
    return 1;
}

static void result_path(char *out, size_t n) {
    char exe[MAX_PATH];
    DWORD len = GetModuleFileNameA(NULL, exe, MAX_PATH);
    if (len == 0 || len >= MAX_PATH) { snprintf(out, n, "wens-d3d11demo-result.txt"); return; }
    char *slash = strrchr(exe, '\\');
    if (slash) slash[1] = 0; else exe[0] = 0;
    snprintf(out, n, "%swens-d3d11demo-result.txt", exe);
}

int WINAPI WinMain(HINSTANCE inst, HINSTANCE prev, LPSTR cmd, int show) {
    (void)prev; (void)show;
    double seconds = 20;
    long tris = 200000;
    long width = 1280, height = 720;
    if (cmd && *cmd) {
        char *p = cmd, *end = NULL;
        double s = strtod(p, &end);
        if (end != p && s >= 1 && s <= 3600) seconds = s;
        p = end;
        long v = strtol(p, &end, 10);
        if (end != p && v >= 1 && v <= 10000000) tris = v;
        p = end;
        v = strtol(p, &end, 10);
        if (end != p && v >= 160 && v <= 7680) width = v;
        p = end;
        v = strtol(p, &end, 10);
        if (end != p && v >= 120 && v <= 4320) height = v;
    }

    WNDCLASSA wc = {0};
    wc.lpfnWndProc = wndproc;
    wc.hInstance = inst;
    wc.hCursor = LoadCursor(NULL, IDC_ARROW);
    wc.lpszClassName = "wens_d3d11demo";
    if (!RegisterClassA(&wc)) return 1;
    RECT rc = {0, 0, width, height};
    AdjustWindowRect(&rc, WS_OVERLAPPEDWINDOW, FALSE);
    HWND hwnd = CreateWindowA("wens_d3d11demo", "wens-d3d11demo", WS_OVERLAPPEDWINDOW | WS_VISIBLE,
                              CW_USEDEFAULT, CW_USEDEFAULT, rc.right - rc.left, rc.bottom - rc.top,
                              NULL, NULL, inst, NULL);
    if (!hwnd) return 2;

    DXGI_SWAP_CHAIN_DESC sd = {0};
    sd.BufferCount = 2;
    sd.BufferDesc.Width = (UINT)width;
    sd.BufferDesc.Height = (UINT)height;
    sd.BufferDesc.Format = DXGI_FORMAT_R8G8B8A8_UNORM;
    sd.BufferUsage = DXGI_USAGE_RENDER_TARGET_OUTPUT;
    sd.OutputWindow = hwnd;
    sd.SampleDesc.Count = 1;
    sd.Windowed = TRUE;
    sd.SwapEffect = DXGI_SWAP_EFFECT_FLIP_DISCARD;

    ID3D11Device *dev = NULL;
    ID3D11DeviceContext *ctx = NULL;
    IDXGISwapChain *sc = NULL;
    D3D_FEATURE_LEVEL fl;
    HRESULT hr = D3D11CreateDeviceAndSwapChain(NULL, D3D_DRIVER_TYPE_HARDWARE, NULL, 0, NULL, 0,
                                               D3D11_SDK_VERSION, &sd, &sc, &dev, &fl, &ctx);
    if (FAILED(hr)) return fail(hwnd, "D3D11CreateDeviceAndSwapChain", hr);

    char adapter[256] = "unknown";
    IDXGIDevice *dxgiDev = NULL;
    if (SUCCEEDED(ID3D11Device_QueryInterface(dev, &IID_IDXGIDevice, (void **)&dxgiDev))) {
        IDXGIAdapter *ad = NULL;
        if (SUCCEEDED(IDXGIDevice_GetAdapter(dxgiDev, &ad))) {
            DXGI_ADAPTER_DESC desc;
            if (SUCCEEDED(IDXGIAdapter_GetDesc(ad, &desc)))
                WideCharToMultiByte(CP_UTF8, 0, desc.Description, -1, adapter, sizeof(adapter), NULL, NULL);
            IDXGIAdapter_Release(ad);
        }
        IDXGIDevice_Release(dxgiDev);
    }

    HMODULE comp = LoadLibraryA("d3dcompiler_47.dll");
    compile_fn compile = comp ? (compile_fn)(void *)GetProcAddress(comp, "D3DCompile") : NULL;
    if (!compile) return fail(hwnd, "loading d3dcompiler_47.dll", E_FAIL);
    ID3DBlob *vsb = NULL, *psb = NULL, *err = NULL;
    hr = compile(kShader, strlen(kShader), "demo", NULL, NULL, "vs", "vs_4_0", 0, 0, &vsb, &err);
    if (FAILED(hr)) return fail(hwnd, "vertex shader compile", hr);
    hr = compile(kShader, strlen(kShader), "demo", NULL, NULL, "ps", "ps_4_0", 0, 0, &psb, &err);
    if (FAILED(hr)) return fail(hwnd, "pixel shader compile", hr);
    ID3D11VertexShader *vs = NULL;
    ID3D11PixelShader *ps = NULL;
    hr = ID3D11Device_CreateVertexShader(dev, ID3D10Blob_GetBufferPointer(vsb), ID3D10Blob_GetBufferSize(vsb), NULL, &vs);
    if (FAILED(hr)) return fail(hwnd, "CreateVertexShader", hr);
    hr = ID3D11Device_CreatePixelShader(dev, ID3D10Blob_GetBufferPointer(psb), ID3D10Blob_GetBufferSize(psb), NULL, &ps);
    if (FAILED(hr)) return fail(hwnd, "CreatePixelShader", hr);

    float cbdata[4] = {0, (float)tris, 0, 0};
    D3D11_BUFFER_DESC bd = {0};
    bd.ByteWidth = sizeof(cbdata);
    bd.Usage = D3D11_USAGE_DEFAULT;
    bd.BindFlags = D3D11_BIND_CONSTANT_BUFFER;
    ID3D11Buffer *cb = NULL;
    hr = ID3D11Device_CreateBuffer(dev, &bd, NULL, &cb);
    if (FAILED(hr)) return fail(hwnd, "CreateBuffer", hr);

    ID3D11Texture2D *bb = NULL;
    ID3D11RenderTargetView *rtv = NULL;
    hr = IDXGISwapChain_GetBuffer(sc, 0, &IID_ID3D11Texture2D, (void **)&bb);
    if (FAILED(hr)) return fail(hwnd, "GetBuffer", hr);
    hr = ID3D11Device_CreateRenderTargetView(dev, (ID3D11Resource *)bb, NULL, &rtv);
    ID3D11Texture2D_Release(bb);
    if (FAILED(hr)) return fail(hwnd, "CreateRenderTargetView", hr);

    D3D11_VIEWPORT vp = {0, 0, (float)width, (float)height, 0, 1};
    LARGE_INTEGER freq, t0, now, last;
    QueryPerformanceFrequency(&freq);
    QueryPerformanceCounter(&t0);
    last = t0;
    long frames = 0, since_frames = 0;
    double elapsed = 0;
    const float clear[4] = {0.05f, 0.07f, 0.10f, 1.0f};
    char title[512];

    while (g_running && elapsed < seconds) {
        MSG msg;
        while (PeekMessageA(&msg, NULL, 0, 0, PM_REMOVE)) { TranslateMessage(&msg); DispatchMessageA(&msg); }
        if (!g_running) break;
        cbdata[0] = (float)elapsed;
        ID3D11DeviceContext_UpdateSubresource(ctx, (ID3D11Resource *)cb, 0, NULL, cbdata, 0, 0);
        ID3D11DeviceContext_OMSetRenderTargets(ctx, 1, &rtv, NULL);
        ID3D11DeviceContext_RSSetViewports(ctx, 1, &vp);
        ID3D11DeviceContext_ClearRenderTargetView(ctx, rtv, clear);
        ID3D11DeviceContext_IASetPrimitiveTopology(ctx, D3D11_PRIMITIVE_TOPOLOGY_TRIANGLELIST);
        ID3D11DeviceContext_IASetInputLayout(ctx, NULL);
        ID3D11DeviceContext_VSSetShader(ctx, vs, NULL, 0);
        ID3D11DeviceContext_VSSetConstantBuffers(ctx, 0, 1, &cb);
        ID3D11DeviceContext_PSSetShader(ctx, ps, NULL, 0);
        ID3D11DeviceContext_Draw(ctx, (UINT)(tris * 3), 0);
        hr = IDXGISwapChain_Present(sc, 0, 0);
        if (FAILED(hr)) return fail(hwnd, "Present", hr);
        frames++;
        since_frames++;
        QueryPerformanceCounter(&now);
        elapsed = (double)(now.QuadPart - t0.QuadPart) / (double)freq.QuadPart;
        double since = (double)(now.QuadPart - last.QuadPart) / (double)freq.QuadPart;
        if (since >= 1.0) {
            snprintf(title, sizeof(title), "wens-d3d11demo | %.1f FPS | %ldx%ld | %ld triangles | %s | %.0fs left",
                     since_frames / since, width, height, tris, adapter, seconds - elapsed);
            SetWindowTextA(hwnd, title);
            since_frames = 0;
            last = now;
        }
    }

    double fps = elapsed > 0 ? frames / elapsed : 0;
    char path[MAX_PATH + 32];
    result_path(path, sizeof(path));
    FILE *f = fopen(path, "w");
    if (f) {
        fprintf(f, "adapter=%s\nfeature_level=0x%x\nresolution=%ldx%ld\ntriangles_per_frame=%ld\nframes=%ld\nseconds=%.2f\navg_fps=%.2f\n",
                adapter, (unsigned)fl, width, height, tris, frames, elapsed, fps);
        fclose(f);
    }
    ID3D11RenderTargetView_Release(rtv);
    ID3D11Buffer_Release(cb);
    ID3D11PixelShader_Release(ps);
    ID3D11VertexShader_Release(vs);
    ID3D10Blob_Release(psb);
    ID3D10Blob_Release(vsb);
    IDXGISwapChain_Release(sc);
    ID3D11DeviceContext_Release(ctx);
    ID3D11Device_Release(dev);
    DestroyWindow(hwnd);
    return 0;
}
