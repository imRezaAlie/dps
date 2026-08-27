(function () {
  "use strict";

  var MAX_FILE_BYTES = 50 * 1024 * 1024;

  function $(id) {
    return document.getElementById(id);
  }

  function apiKey() {
    return $("api-key").value.trim();
  }

  function headers() {
    var h = { Accept: "application/json" };
    var key = apiKey();
    if (key) h["X-API-Key"] = key;
    return h;
  }

  function show(el, text, ok) {
    el.hidden = false;
    el.textContent = text;
    el.className = "result " + (ok ? "ok" : "err");
  }

  function json(res) {
    return res.text().then(function (text) {
      try {
        return { status: res.status, body: JSON.parse(text) };
      } catch (e) {
        return { status: res.status, body: { error: { message: text || res.statusText } } };
      }
    });
  }

  function pretty(obj) {
    return JSON.stringify(obj, null, 2);
  }

  function toHex(buffer) {
    var bytes = new Uint8Array(buffer);
    var out = "";
    for (var i = 0; i < bytes.length; i++) {
      out += bytes[i].toString(16).padStart(2, "0");
    }
    return out;
  }

  function hashFile(file) {
    if (file.size > MAX_FILE_BYTES) {
      return Promise.reject(new Error("file is larger than 50 MB; hash it locally and paste the digest"));
    }
    return file.arrayBuffer().then(function (buf) {
      return crypto.subtle.digest("SHA-256", buf);
    }).then(toHex);
  }

  // Subtle parallax on the hero illustration.
  var layers = document.querySelectorAll(".parallax");
  if (layers.length && !window.matchMedia("(prefers-reduced-motion: reduce)").matches) {
    window.addEventListener("pointermove", function (e) {
      var x = (e.clientX / window.innerWidth - 0.5) * 2;
      var y = (e.clientY / window.innerHeight - 0.5) * 2;
      layers.forEach(function (layer) {
        var depth = parseFloat(layer.getAttribute("data-depth") || "0.04");
        layer.style.transform = "translate(" + (x * depth * 40) + "px, " + (y * depth * 28) + "px)";
      });
    }, { passive: true });
  }

  var fileInput = $("file-input");
  var drop = fileInput.closest(".drop");
  var fileLabel = $("file-label");
  var registerHash = $("register-hash");
  var meter = $("hash-meter");
  var meterBar = $("hash-meter-bar");

  ["dragenter", "dragover"].forEach(function (ev) {
    drop.addEventListener(ev, function (e) {
      e.preventDefault();
      drop.classList.add("is-on");
    });
  });
  ["dragleave", "drop"].forEach(function (ev) {
    drop.addEventListener(ev, function (e) {
      e.preventDefault();
      drop.classList.remove("is-on");
    });
  });
  drop.addEventListener("drop", function (e) {
    if (e.dataTransfer.files[0]) {
      fileInput.files = e.dataTransfer.files;
      onFile(e.dataTransfer.files[0]);
    }
  });
  fileInput.addEventListener("change", function () {
    if (fileInput.files[0]) onFile(fileInput.files[0]);
  });

  function onFile(file) {
    fileLabel.textContent = "Dissolving “" + file.name + "” into SHA-256…";
    meter.hidden = false;
    meter.classList.add("is-run");
    meterBar.style.width = "0%";
    hashFile(file).then(function (digest) {
      registerHash.value = digest;
      meter.classList.remove("is-run");
      meterBar.style.width = "100%";
      fileLabel.textContent = file.name + " · hashed here, not uploaded";
      registerHash.classList.add("fresh");
      setTimeout(function () { registerHash.classList.remove("fresh"); }, 900);
    }).catch(function (err) {
      meter.classList.remove("is-run");
      meter.hidden = true;
      fileLabel.textContent = err.message;
    });
  }

  $("register-form").addEventListener("submit", function (e) {
    e.preventDefault();
    var out = $("register-out");
    var payload = { hash: registerHash.value.trim(), algorithm: "SHA-256" };
    var meta = $("register-meta").value.trim();
    if (meta) {
      try {
        payload.metadata = JSON.parse(meta);
        if (payload.metadata === null || typeof payload.metadata !== "object" || Array.isArray(payload.metadata)) {
          throw new Error("note must be a JSON object");
        }
      } catch (err) {
        show(out, err.message, false);
        return;
      }
    }
    fetch("/api/v1/proofs", {
      method: "POST",
      headers: Object.assign({ "Content-Type": "application/json" }, headers()),
      body: JSON.stringify(payload)
    }).then(json).then(function (r) {
      show(out, pretty(r.body), r.status === 201);
    }).catch(function (err) {
      show(out, err.message, false);
    });
  });

  $("verify-form").addEventListener("submit", function (e) {
    e.preventDefault();
    var out = $("verify-out");
    fetch("/api/v1/proofs/verify", {
      method: "POST",
      headers: Object.assign({ "Content-Type": "application/json" }, headers()),
      body: JSON.stringify({ hash: $("verify-hash").value.trim(), algorithm: "SHA-256" })
    }).then(json).then(function (r) {
      show(out, pretty(r.body), r.status === 200 && r.body.valid === true);
    }).catch(function (err) {
      show(out, err.message, false);
    });
  });

  var lookupMode = "proof";
  $("lookup-form").querySelectorAll("button[data-mode]").forEach(function (btn) {
    btn.addEventListener("click", function () {
      lookupMode = btn.getAttribute("data-mode");
    });
  });
  $("lookup-form").addEventListener("submit", function (e) {
    e.preventDefault();
    var id = $("lookup-id").value.trim();
    var path = lookupMode === "evidence"
      ? "/api/v1/proofs/" + encodeURIComponent(id) + "/evidence"
      : "/api/v1/proofs/" + encodeURIComponent(id);
    var out = $("lookup-out");
    fetch(path, { headers: headers() }).then(json).then(function (r) {
      show(out, pretty(r.body), r.status === 200);
    }).catch(function (err) {
      show(out, err.message, false);
    });
  });

  $("chain-form").addEventListener("submit", function (e) {
    e.preventDefault();
    var out = $("chain-out");
    var btn = $("chain-submit");
    var viz = $("chain-viz");
    viz.classList.remove("is-ok", "is-bad");
    btn.disabled = true;
    btn.querySelector("span").textContent = "Checking chain…";
    fetch("/api/v1/chain/verify", {
      method: "POST",
      headers: Object.assign({ "Content-Type": "application/json" }, headers()),
      body: "{}"
    }).then(json).then(function (r) {
      var ok = r.status === 200 && r.body.valid === true;
      show(out, pretty(r.body), ok);
      viz.classList.add(ok ? "is-ok" : "is-bad");
    }).catch(function (err) {
      show(out, err.message, false);
      viz.classList.add("is-bad");
    }).finally(function () {
      btn.disabled = false;
      btn.querySelector("span").textContent = "Verify evidence chain";
    });
  });
})();
