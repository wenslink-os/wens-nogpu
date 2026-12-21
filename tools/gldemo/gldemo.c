/*
 * wens-gldemo: minimal OpenGL load generator for testing wens-nogpu.
 * Opens a 1280x720 window, draws N shaded rotating triangles per frame for a
 * fixed time, shows live FPS and the active OpenGL renderer in the title, and
 * writes wens-gldemo-result.txt next to the executable.
 *
 * Usage: wens-gldemo.exe [seconds=20] [triangles=20000]
 * Build: x86_64-w64-mingw32-gcc -O2 -mwindows gldemo.c -lopengl32 -lgdi32 -o wens-gldemo.exe
 * License: Apache-2.0 (part of wens-nogpu).
 */
#include <windows.h>
#include <GL/gl.h>
#include <math.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

static volatile int g_running = 1;

static LRESULT CALLBACK wndproc(HWND h, UINT m, WPARAM w, LPARAM l) {
    if (m == WM_CLOSE || m == WM_DESTROY || (m == WM_KEYDOWN && w == VK_ESCAPE)) {
        g_running = 0;
        if (m == WM_DESTROY) PostQuitMessage(0);
        return 0;
    }
    return DefWindowProcA(h, m, w, l);
}

static void result_path(char *out, size_t n) {
    char exe[MAX_PATH];
    DWORD len = GetModuleFileNameA(NULL, exe, MAX_PATH);
    if (len == 0 || len >= MAX_PATH) { snprintf(out, n, "wens-gldemo-result.txt"); return; }
    char *slash = strrchr(exe, '\\');
    if (slash) slash[1] = 0; else exe[0] = 0;
    snprintf(out, n, "%swens-gldemo-result.txt", exe);
}

int WINAPI WinMain(HINSTANCE inst, HINSTANCE prev, LPSTR cmd, int show) {
    (void)prev; (void)show;
    double seconds = 20;
    long tris = 20000;
    if (cmd && *cmd) {
        char *end = NULL;
        double s = strtod(cmd, &end);
        if (end != cmd && s >= 1 && s <= 3600) seconds = s;
        if (end && *end) {
            long t = strtol(end, NULL, 10);
            if (t >= 1 && t <= 2000000) tris = t;
        }
    }

    WNDCLASSA wc = {0};
    wc.style = CS_OWNDC;
    wc.lpfnWndProc = wndproc;
    wc.hInstance = inst;
    wc.hCursor = LoadCursor(NULL, IDC_ARROW);
    wc.lpszClassName = "wens_gldemo";
    if (!RegisterClassA(&wc)) return 1;

    RECT r = {0, 0, 1280, 720};
    AdjustWindowRect(&r, WS_OVERLAPPEDWINDOW, FALSE);
    HWND hwnd = CreateWindowA("wens_gldemo", "wens-gldemo", WS_OVERLAPPEDWINDOW | WS_VISIBLE,
                              CW_USEDEFAULT, CW_USEDEFAULT, r.right - r.left, r.bottom - r.top,
                              NULL, NULL, inst, NULL);
    if (!hwnd) return 2;
    HDC dc = GetDC(hwnd);

    PIXELFORMATDESCRIPTOR pfd = {0};
    pfd.nSize = sizeof(pfd);
    pfd.nVersion = 1;
    pfd.dwFlags = PFD_DRAW_TO_WINDOW | PFD_SUPPORT_OPENGL | PFD_DOUBLEBUFFER;
    pfd.iPixelType = PFD_TYPE_RGBA;
    pfd.cColorBits = 32;
    pfd.cDepthBits = 24;
    int pf = ChoosePixelFormat(dc, &pfd);
    if (!pf || !SetPixelFormat(dc, pf, &pfd)) {
        MessageBoxA(hwnd, "No OpenGL pixel format available.", "wens-gldemo", MB_ICONERROR);
        return 3;
    }
    HGLRC rc = wglCreateContext(dc);
    if (!rc || !wglMakeCurrent(dc, rc)) {
        MessageBoxA(hwnd, "Could not create an OpenGL context.", "wens-gldemo", MB_ICONERROR);
        return 4;
    }

    /* Disable vsync when available so the renderer, not the display, sets the pace. */
    typedef BOOL (WINAPI *swapfn)(int);
    swapfn swapInterval = (swapfn)(void *)wglGetProcAddress("wglSwapIntervalEXT");
    if (swapInterval) swapInterval(0);

    const char *renderer = (const char *)glGetString(GL_RENDERER);
    const char *vendor = (const char *)glGetString(GL_VENDOR);
    const char *version = (const char *)glGetString(GL_VERSION);
    if (!renderer) renderer = "unknown";
    if (!vendor) vendor = "unknown";
    if (!version) version = "unknown";

    LARGE_INTEGER freq, t0, now, last;
    QueryPerformanceFrequency(&freq);
    QueryPerformanceCounter(&t0);
    last = t0;
    long frames = 0, frames_since = 0;
    double elapsed = 0;
    char title[512];

    glEnable(GL_DEPTH_TEST);
    while (g_running && elapsed < seconds) {
        MSG msg;
        while (PeekMessageA(&msg, NULL, 0, 0, PM_REMOVE)) {
            TranslateMessage(&msg);
            DispatchMessageA(&msg);
        }
        if (!g_running) break;

        RECT cr;
        GetClientRect(hwnd, &cr);
        glViewport(0, 0, cr.right > 0 ? cr.right : 1, cr.bottom > 0 ? cr.bottom : 1);
        glClearColor(0.05f, 0.07f, 0.10f, 1.0f);
        glClear(GL_COLOR_BUFFER_BIT | GL_DEPTH_BUFFER_BIT);
        glMatrixMode(GL_MODELVIEW);
        glLoadIdentity();
        glRotatef((float)(elapsed * 40.0), 0.3f, 1.0f, 0.2f);

        glBegin(GL_TRIANGLES);
        for (long i = 0; i < tris; i++) {
            float a = (float)i * 0.618034f;
            float rad = 0.15f + 0.8f * (float)(i % 997) / 997.0f;
            float x = rad * cosf(a), y = rad * sinf(a), z = ((float)(i % 101) / 101.0f) - 0.5f;
            float s = 0.02f;
            glColor3f(0.5f + 0.5f * cosf(a), 0.5f + 0.5f * sinf(a * 0.7f), 0.6f);
            glVertex3f(x - s, y - s, z);
            glColor3f(0.2f, 0.6f + 0.4f * sinf(a), 0.9f);
            glVertex3f(x + s, y - s, z);
            glColor3f(0.9f, 0.4f, 0.3f + 0.5f * cosf(a * 1.3f));
            glVertex3f(x, y + s, z);
        }
        glEnd();
        SwapBuffers(dc);
        frames++;
        frames_since++;

        QueryPerformanceCounter(&now);
        elapsed = (double)(now.QuadPart - t0.QuadPart) / (double)freq.QuadPart;
        double since = (double)(now.QuadPart - last.QuadPart) / (double)freq.QuadPart;
        if (since >= 1.0) {
            snprintf(title, sizeof(title), "wens-gldemo | %.1f FPS | %ld triangles | %s | %.0fs left",
                     frames_since / since, tris, renderer, seconds - elapsed);
            SetWindowTextA(hwnd, title);
            frames_since = 0;
            last = now;
        }
    }

    double fps = elapsed > 0 ? frames / elapsed : 0;
    char path[MAX_PATH + 32];
    result_path(path, sizeof(path));
    FILE *f = fopen(path, "w");
    if (f) {
        fprintf(f, "renderer=%s\nvendor=%s\nversion=%s\ntriangles_per_frame=%ld\nframes=%ld\nseconds=%.2f\navg_fps=%.2f\n",
                renderer, vendor, version, tris, frames, elapsed, fps);
        fclose(f);
    }
    wglMakeCurrent(NULL, NULL);
    wglDeleteContext(rc);
    ReleaseDC(hwnd, dc);
    DestroyWindow(hwnd);
    return 0;
}
