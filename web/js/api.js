// Thin fetch wrapper for the AturAtur JSON API.
(function () {
  class ApiError extends Error {
    constructor(code, status) {
      super(code);
      this.code = code;
      this.status = status;
    }
  }

  async function request(method, path, body) {
    let res;
    try {
      res = await fetch(path, {
        method,
        headers: body ? { "Content-Type": "application/json" } : undefined,
        body: body ? JSON.stringify(body) : undefined,
      });
    } catch (_) {
      throw new ApiError("network", 0);
    }
    const data = await res.json().catch(() => null);
    if (!res.ok) throw new ApiError(data?.error?.code || "unknown", res.status);
    return data;
  }

  // multipart upload: the browser sets the Content-Type (with boundary) itself
  async function upload(path, formData) {
    let res;
    try {
      res = await fetch(path, { method: "POST", body: formData });
    } catch (_) {
      throw new ApiError("network", 0);
    }
    const data = await res.json().catch(() => null);
    if (!res.ok) throw new ApiError(data?.error?.code || "unknown", res.status);
    return data;
  }

  window.api = {
    upload,
    ApiError,
    get: (path) => request("GET", path),
    post: (path, body) => request("POST", path, body),
    put: (path, body) => request("PUT", path, body),
    patch: (path, body) => request("PATCH", path, body),
    del: (path) => request("DELETE", path),
  };
})();
