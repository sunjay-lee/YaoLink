#define WIN32_LEAN_AND_MEAN
#include <windows.h>
#include <initguid.h>
#include <objbase.h>
#include <shlguid.h>
#include <credentialprovider.h>
#include <new>
#include <strsafe.h>
#include "account.hpp"
#include "monitor.hpp"

namespace yl {
static LONG objects = 0;
static HINSTANCE module = nullptr;
class Lifetime {
    LONG refs = 1;
protected:
    Lifetime() { InterlockedIncrement(&objects); }
    ~Lifetime() { InterlockedDecrement(&objects); }
    ULONG add() { return InterlockedIncrement(&refs); }
    ULONG drop() { return InterlockedDecrement(&refs); }
};

static HRESULT duplicate(PCWSTR original, PWSTR* value) {
    if (!value) return E_POINTER;
    size_t bytes = (wcslen(original) + 1) * sizeof(wchar_t);
    *value = static_cast<PWSTR>(CoTaskMemAlloc(bytes));
    if (!*value) return E_OUTOFMEMORY;
    memcpy(*value, original, bytes);
    return S_OK;
}

enum Field : DWORD { Logo, Name, Hint, Submit, FieldCount };
struct FieldSpec {
    CREDENTIAL_PROVIDER_FIELD_TYPE type;
    PCWSTR label;
    const GUID* purpose;
    CREDENTIAL_PROVIDER_FIELD_STATE state;
};
const FieldSpec fields[] = {
    { CPFT_TILE_IMAGE, L"YaoLink", &CPFG_CREDENTIAL_PROVIDER_LOGO, CPFS_DISPLAY_IN_BOTH },
    { CPFT_SMALL_TEXT, L"YaoLink 手机解锁", &CPFG_CREDENTIAL_PROVIDER_LABEL, CPFS_HIDDEN },
    { CPFT_SMALL_TEXT, L"请在已配对的手机上验证指纹。授权后若未登录，请点击箭头。", nullptr, CPFS_DISPLAY_IN_SELECTED_TILE },
    { CPFT_SUBMIT_BUTTON, L"使用本次授权", nullptr, CPFS_DISPLAY_IN_SELECTED_TILE },
};
static_assert(ARRAYSIZE(fields) == FieldCount);

static HRESULT makeLogo(HBITMAP* result) {
    if (!result) return E_POINTER;
    *result = nullptr;
    BITMAPINFO info{};
    info.bmiHeader.biSize = sizeof(BITMAPINFOHEADER);
    info.bmiHeader.biWidth = 128;
    info.bmiHeader.biHeight = -128;
    info.bmiHeader.biPlanes = 1;
    info.bmiHeader.biBitCount = 32;
    info.bmiHeader.biCompression = BI_RGB;
    void* memory = nullptr;
    HBITMAP image = CreateDIBSection(nullptr, &info, DIB_RGB_COLORS, &memory, nullptr, 0);
    if (!image || !memory) {
        if (image) DeleteObject(image);
        return E_OUTOFMEMORY;
    }
    auto* pixels = static_cast<DWORD*>(memory);
    for (int i = 0; i < 128 * 128; ++i) {
        int x = i % 128 - 64, y = i / 128 - 64;
        int dx = abs(x) > 22 ? abs(x) - 22 : 0, dy = abs(y) > 41 ? abs(y) - 41 : 0;
        int d = dx * dx + dy * dy;
        bool outline = d <= 121 && d >= 16;
        bool marker = abs(x) < 11 && y >= 33 && y <= 38;
        bool tick = (x >= -17 && x < -3 && abs(y - x - 10) <= 4) ||
                    (x >= -4 && x <= 17 && abs(y + x - 3) <= 4);
        pixels[i] = outline || marker || tick ? 0xffffffff : 0;
    }
    *result = image;
    return S_OK;
}

class Credential final : public ICredentialProviderCredential2, private Lifetime {
    Account identity;
    CREDENTIAL_PROVIDER_USAGE_SCENARIO usage;
    bool active = true;
    Id pending;
    Id attempted;

public:
    Credential(const Account& account, CREDENTIAL_PROVIDER_USAGE_SCENARIO scenario)
        : identity(account), usage(scenario) {}
    void disable() { active = false; pending = {}; }
    bool offer(const Id& id) {
        if (!id.valid()) { pending = {}; return false; }
        if (!active || pending == id || attempted == id) return false;
        pending = id;
        return pending.valid();
    }
    bool offered() const { return active && pending.valid(); }
    HRESULT STDMETHODCALLTYPE QueryInterface(REFIID iid, void** out) override {
        if (!out) return E_POINTER;
        *out = nullptr;
        if (iid != IID_IUnknown && iid != IID_ICredentialProviderCredential &&
            iid != IID_ICredentialProviderCredential2) return E_NOINTERFACE;
        *out = static_cast<ICredentialProviderCredential2*>(this);
        AddRef();
        return S_OK;
    }
    ULONG STDMETHODCALLTYPE AddRef() override { return add(); }
    ULONG STDMETHODCALLTYPE Release() override {
        ULONG n = drop(); if (!n) delete this; return n;
    }
    HRESULT STDMETHODCALLTYPE GetUserSid(PWSTR* value) override { return duplicate(identity.sid, value); }
    HRESULT STDMETHODCALLTYPE Advise(ICredentialProviderCredentialEvents*) override { return S_OK; }
    HRESULT STDMETHODCALLTYPE UnAdvise() override { return S_OK; }
    HRESULT STDMETHODCALLTYPE SetSelected(BOOL* immediately) override {
        if (!immediately) return E_POINTER;
        *immediately = offered();
        return S_OK;
    }
    HRESULT STDMETHODCALLTYPE SetDeselected() override { return S_OK; }
    HRESULT STDMETHODCALLTYPE GetFieldState(DWORD id, CREDENTIAL_PROVIDER_FIELD_STATE* state,
            CREDENTIAL_PROVIDER_FIELD_INTERACTIVE_STATE* interactive) override {
        if (id >= FieldCount) return E_INVALIDARG;
        if (state) *state = fields[id].state;
        if (interactive) *interactive = CPFIS_NONE;
        return S_OK;
    }
    HRESULT STDMETHODCALLTYPE GetStringValue(DWORD id, PWSTR* value) override {
        if (id != Name && id != Hint && id != Submit) return E_INVALIDARG;
        return duplicate(fields[id].label, value);
    }
    HRESULT STDMETHODCALLTYPE GetBitmapValue(DWORD id, HBITMAP* value) override {
        return id == Logo ? makeLogo(value) : E_INVALIDARG;
    }
    HRESULT STDMETHODCALLTYPE GetSubmitButtonValue(DWORD id, DWORD* adjacent) override {
        if (id != Submit) return E_INVALIDARG;
        if (!adjacent) return E_POINTER;
        *adjacent = Hint;
        return S_OK;
    }
    HRESULT STDMETHODCALLTYPE GetCheckboxValue(DWORD,BOOL*,PWSTR*) override { return E_NOTIMPL; }
    HRESULT STDMETHODCALLTYPE GetComboBoxValueCount(DWORD,DWORD*,DWORD*) override { return E_NOTIMPL; }
    HRESULT STDMETHODCALLTYPE GetComboBoxValueAt(DWORD,DWORD,PWSTR*) override { return E_NOTIMPL; }
    HRESULT STDMETHODCALLTYPE SetStringValue(DWORD, PCWSTR) override { return E_NOTIMPL; }
    HRESULT STDMETHODCALLTYPE SetCheckboxValue(DWORD, BOOL) override { return E_NOTIMPL; }
    HRESULT STDMETHODCALLTYPE SetComboBoxSelectedValue(DWORD,DWORD) override { return E_NOTIMPL; }
    HRESULT STDMETHODCALLTYPE CommandLinkClicked(DWORD) override { return E_NOTIMPL; }

    HRESULT STDMETHODCALLTYPE GetSerialization(CREDENTIAL_PROVIDER_GET_SERIALIZATION_RESPONSE* outcome,
            CREDENTIAL_PROVIDER_CREDENTIAL_SERIALIZATION* result, PWSTR* status,
            CREDENTIAL_PROVIDER_STATUS_ICON* icon) override {
        if (!outcome || !result) return E_POINTER;
        *outcome = CPGSR_NO_CREDENTIAL_NOT_FINISHED;
        *result = {};
        if (status) *status = nullptr;
        if (icon) *icon = CPSI_NONE;
        Account now;
        if (!active || !now.load() || !(identity == now)) return S_OK;
        // A manual click may arrive between a mobile approval and its first poll.
        Id selected = pending.valid() ? pending : Pipe().poll();
        pending = {};
        if (!selected.valid() || attempted == selected) {
            if (status) duplicate(L"暂无有效授权，请在手机上重新验证。", status);
            return S_OK;
        }
        attempted = selected;
        Password password;
        if (!Pipe().take(selected, password) || !serialize(identity, usage, password, *result)) {
            if (status) duplicate(L"授权失效或登录服务不可用，请重新验证或使用其他登录选项。", status);
            if (icon) *icon = CPSI_WARNING;
            return S_OK;
        }
        *outcome = CPGSR_RETURN_CREDENTIAL_FINISHED;
        return S_OK;
    }
    HRESULT STDMETHODCALLTYPE ReportResult(NTSTATUS result, NTSTATUS, PWSTR* status,
                                            CREDENTIAL_PROVIDER_STATUS_ICON* icon) override {
        pending = {};
        if (status) {
            *status = nullptr;
            if (result < 0) duplicate(L"Windows 未接受本次登录。请使用原有登录选项并检查账户设置。", status);
        }
        if (icon) *icon = result < 0 ? CPSI_ERROR : CPSI_NONE;
        return S_OK;
    }
};

class Provider final : public ICredentialProvider, public ICredentialProviderSetUserArray,
                       private Lifetime {
    CREDENTIAL_PROVIDER_USAGE_SCENARIO scenario = CPUS_INVALID;
    ICredentialProviderEvents* events = nullptr;
    UINT_PTR context = 0;
    Credential* tile = nullptr;
    Account target{};
    bool eligible = false;
    bool autoRequest = false;
    HWND window = nullptr;
    ATOM atom = 0;
    Monitor* monitor = nullptr;

    static LRESULT CALLBACK windowProc(HWND w, UINT m, WPARAM wp, LPARAM lp) {
        if (m != PollMessage) return DefWindowProcW(w, m, wp, lp);
        auto* self = reinterpret_cast<Provider*>(GetWindowLongPtrW(w, GWLP_USERDATA));
        if (self && self->window == w) {
            self->AddRef();
            self->changed();
            self->Release();
        }
        return 0;
    }
    void changed() {
        if (!monitor || !events || !tile) return;
        autoRequest = tile->offer(monitor->current());
        if (!autoRequest) return;
        auto* sink = events;
        sink->AddRef();
        sink->CredentialsChanged(context);
        sink->Release();
    }
    void stop() {
        autoRequest = false;
        if (monitor) { monitor->close(); monitor = nullptr; }
        if (window) {
            SetWindowLongPtrW(window, GWLP_USERDATA, 0);
            DestroyWindow(window);
            window = nullptr;
        }
        if (atom) { UnregisterClassW(MAKEINTATOM(atom), module); atom = 0; }
        if (tile) { tile->disable(); tile->Release(); tile = nullptr; }
    }
    void start() {
        if (!eligible || scenario == CPUS_INVALID) return;
        if (!tile) tile = new (std::nothrow) Credential(target, scenario);
        if (!tile || !events || monitor || window) return;
        WCHAR name[80]{};
        if (FAILED(StringCchPrintfW(name, ARRAYSIZE(name), L"YaoLinkMonitor-%p", static_cast<void*>(this)))) return;
        WNDCLASSW wc{};
        wc.hInstance = module;
        wc.lpfnWndProc = windowProc;
        wc.lpszClassName = name;
        atom = RegisterClassW(&wc);
        if (!atom) return;
        window = CreateWindowExW(0, MAKEINTATOM(atom), nullptr, 0, 0, 0, 0, 0, HWND_MESSAGE,
                                 nullptr, module, nullptr);
        if (!window) {
            UnregisterClassW(MAKEINTATOM(atom), module);
            atom = 0;
            return;
        }
        SetWindowLongPtrW(window, GWLP_USERDATA, reinterpret_cast<LONG_PTR>(this));
        monitor = Monitor::begin(window);
    }
public:
    ~Provider() { UnAdvise(); }
    HRESULT STDMETHODCALLTYPE QueryInterface(REFIID iid, void** out) override {
        if (!out) return E_POINTER;
        *out = nullptr;
        if (iid == IID_IUnknown || iid == IID_ICredentialProvider)
            *out = static_cast<ICredentialProvider*>(this);
        else if (iid == IID_ICredentialProviderSetUserArray)
            *out = static_cast<ICredentialProviderSetUserArray*>(this);
        else return E_NOINTERFACE;
        AddRef();
        return S_OK;
    }
    ULONG STDMETHODCALLTYPE AddRef() override { return add(); }
    ULONG STDMETHODCALLTYPE Release() override {
        ULONG n = drop(); if (!n) delete this; return n;
    }
    HRESULT STDMETHODCALLTYPE SetUsageScenario(CREDENTIAL_PROVIDER_USAGE_SCENARIO usage, DWORD) override {
        if (usage != CPUS_LOGON && usage != CPUS_UNLOCK_WORKSTATION) {
            stop();
            scenario = CPUS_INVALID;
            return E_NOTIMPL;
        }
        if (usage != scenario) { stop(); scenario = usage; }
        start();
        return S_OK;
    }
    HRESULT STDMETHODCALLTYPE SetSerialization(const CREDENTIAL_PROVIDER_CREDENTIAL_SERIALIZATION*) override {
        return E_NOTIMPL;
    }
    HRESULT STDMETHODCALLTYPE SetUserArray(ICredentialProviderUserArray* users) override {
        Account found;
        if (found.load() && found.listed(users)) {
            if (!(found == target)) stop();
            target = found;
            eligible = true;
            start();
        } else {
            eligible = false;
            stop();
        }
        return S_OK;
    }
    HRESULT STDMETHODCALLTYPE Advise(ICredentialProviderEvents* sink, UINT_PTR token) override {
        if (!sink) return E_POINTER;
        sink->AddRef();
        if (events) events->Release();
        events = sink;
        context = token;
        start();
        return S_OK;
    }
    HRESULT STDMETHODCALLTYPE UnAdvise() override {
        stop();
        auto* old = events;
        events = nullptr;
        context = 0;
        if (old) old->Release();
        return S_OK;
    }
    HRESULT STDMETHODCALLTYPE GetFieldDescriptorCount(DWORD* count) override {
        if (!count) return E_POINTER;
        *count = FieldCount;
        return S_OK;
    }
    HRESULT STDMETHODCALLTYPE GetFieldDescriptorAt(DWORD i, CREDENTIAL_PROVIDER_FIELD_DESCRIPTOR** out) override {
        if (!out) return E_POINTER;
        *out = nullptr;
        if (i >= FieldCount) return E_INVALIDARG;
        using Descriptor = CREDENTIAL_PROVIDER_FIELD_DESCRIPTOR;
        auto* descriptor = static_cast<Descriptor*>(CoTaskMemAlloc(sizeof(Descriptor)));
        if (!descriptor) return E_OUTOFMEMORY;
        *descriptor = {i, fields[i].type, nullptr, fields[i].purpose ? *fields[i].purpose : GUID{}};
        HRESULT hr = duplicate(fields[i].label, &descriptor->pszLabel);
        if (FAILED(hr)) { CoTaskMemFree(descriptor); return hr; }
        *out = descriptor;
        return S_OK;
    }
    HRESULT STDMETHODCALLTYPE GetCredentialCount(DWORD* count, DWORD* preferred, BOOL* submit) override {
        if (!count || !preferred || !submit) return E_POINTER;
        *count = tile ? 1 : 0;
        *submit = tile && autoRequest && tile->offered();
        *preferred = (*submit || (tile && scenario == CPUS_UNLOCK_WORKSTATION))
                   ? 0 : CREDENTIAL_PROVIDER_NO_DEFAULT;
        autoRequest = false;
        return S_OK;
    }
    HRESULT STDMETHODCALLTYPE GetCredentialAt(DWORD index, ICredentialProviderCredential** out) override {
        if (!out) return E_POINTER;
        *out = nullptr;
        if (!tile || index != 0) return E_INVALIDARG;
        tile->AddRef();
        *out = tile;
        return S_OK;
    }
};

class Factory final : public IClassFactory, private Lifetime {
public:
    HRESULT STDMETHODCALLTYPE QueryInterface(REFIID iid, void** out) override {
        if (!out) return E_POINTER;
        *out = nullptr;
        if (iid != IID_IUnknown && iid != IID_IClassFactory) return E_NOINTERFACE;
        *out = static_cast<IClassFactory*>(this);
        AddRef();
        return S_OK;
    }
    ULONG STDMETHODCALLTYPE AddRef() override { return add(); }
    ULONG STDMETHODCALLTYPE Release() override {
        ULONG n = drop(); if (!n) delete this; return n;
    }
    HRESULT STDMETHODCALLTYPE CreateInstance(IUnknown* outer, REFIID iid, void** out) override {
        if (!out) return E_POINTER;
        *out = nullptr;
        if (outer) return CLASS_E_NOAGGREGATION;
        auto* provider = new (std::nothrow) Provider;
        if (!provider) return E_OUTOFMEMORY;
        HRESULT hr = provider->QueryInterface(iid, out);
        provider->Release();
        return hr;
    }
    HRESULT STDMETHODCALLTYPE LockServer(BOOL lock) override {
        if (lock) InterlockedIncrement(&objects); else InterlockedDecrement(&objects);
        return S_OK;
    }
};
}
extern "C" BOOL WINAPI DllMain(HINSTANCE h, DWORD reason, void*) {
    if (reason == DLL_PROCESS_ATTACH) yl::module = h;
    return TRUE;
}
extern "C" __declspec(dllexport) HRESULT WINAPI DllCanUnloadNow() {
    return InterlockedCompareExchange(&yl::objects, 0, 0) ? S_FALSE : S_OK;
}
extern "C" __declspec(dllexport) HRESULT WINAPI DllGetClassObject(REFCLSID id, REFIID iid, void** out) {
    if (!out) return E_POINTER;
    *out = nullptr;
    if (id != yl::ClassId) return CLASS_E_CLASSNOTAVAILABLE;
    auto* factory = new (std::nothrow) yl::Factory;
    if (!factory) return E_OUTOFMEMORY;
    HRESULT hr = factory->QueryInterface(iid, out);
    factory->Release();
    return hr;
}
