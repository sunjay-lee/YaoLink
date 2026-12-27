"""Static PE checks for the MinGW x64 build. Does not load a Windows DLL."""
import pathlib
import re
import subprocess
import sys

image = pathlib.Path(sys.argv[1])
data = subprocess.check_output(["objdump", "-p", str(image)], text=True)
assert "pei-x86-64" in data
for key in ("HIGH_ENTROPY_VA", "DYNAMIC_BASE", "NX_COMPAT", "DllGetClassObject",
            "DllCanUnloadNow", "CredProtectW", "GetNamedPipeServerProcessId",
            "QueryServiceStatusEx", "LsaLookupAuthenticationPackage"):
    assert key in data, key
for key in ("DllRegisterServer", "LsaLogonUser", "LogonUserW", "GetAsyncKeyState",
            "SetWindowsHookEx", "CredReadW", "CredWriteW", "CreateProcessW"):
    assert key not in data, key
modules = {name.lower() for name in re.findall(r"DLL Name:\s*(\S+)", data)}
assert modules <= {"advapi32.dll","gdi32.dll","kernel32.dll","msvcrt.dll",
                   "ole32.dll","secur32.dll","user32.dll","ucrtbase.dll"}, modules
assert modules, "No imports found"
print("OK: x64 DLL, COM exports, PE protections, system imports only")
