(async function () {
  const go = new Go();
  const errorBanner = document.getElementById("error-banner");
  const generateBtn = document.getElementById("generate-btn");
  const downloadBtn = document.getElementById("download-btn");

  function showError(msg) {
    errorBanner.textContent = msg;
    errorBanner.classList.remove("hidden");
  }

  function hideError() {
    errorBanner.classList.add("hidden");
  }

  // Load WASM
  try {
    const result = await WebAssembly.instantiateStreaming(
      fetch("main.wasm"),
      go.importObject
    );
    go.run(result.instance);
    generateBtn.disabled = false;
    generateBtn.textContent = "Generate";
  } catch (err) {
    showError("Failed to load WASM module: " + err.message);
    return;
  }

  // Parse matrix from textarea. Auto-detects JSON, space-separated, or compact format.
  function parseMatrix(text) {
    text = text.trim();
    if (!text) return [];

    // Try JSON
    if (text.startsWith("[")) {
      try {
        return JSON.parse(text);
      } catch (e) {
        // fall through
      }
    }

    // Line-based parsing
    const lines = text.split("\n").map((l) => l.trim()).filter((l) => l);
    const matrix = [];

    for (const line of lines) {
      // Check if space-separated
      if (line.includes(" ") || line.includes("\t")) {
        const row = line
          .split(/\s+/)
          .map(Number);
        matrix.push(row);
      } else {
        // Compact format: each char is a pixel
        const row = [];
        for (const ch of line) {
          row.push(parseInt(ch, 10) || 0);
        }
        matrix.push(row);
      }
    }
    return matrix;
  }

  generateBtn.addEventListener("click", function () {
    hideError();

    const url = document.getElementById("url-input").value.trim();
    if (!url) {
      showError("Please enter a URL.");
      return;
    }

    const version = parseInt(document.getElementById("version-select").value, 10);
    const mask = parseInt(document.getElementById("mask-select").value, 10);
    const rotation = parseInt(document.getElementById("rotation-select").value, 10);
    const matrix = parseMatrix(document.getElementById("matrix-input").value);

    const request = {
      url: url,
      target: matrix,
      version: version,
      mask: mask,
      rotation: rotation,
    };

    generateBtn.disabled = true;
    generateBtn.textContent = "Generating...";

    // Use setTimeout to let the UI update before blocking on WASM
    setTimeout(function () {
      try {
        const resultJSON = dotqr_encode(JSON.stringify(request));
        const result = JSON.parse(resultJSON);

        if (result.error) {
          showError(result.error);
          document.getElementById("qr-output").innerHTML = "";
          document.getElementById("control-output").innerHTML = "";
          document.getElementById("stats-text").textContent = "";
          downloadBtn.classList.add("hidden");
        } else {
          document.getElementById("qr-output").innerHTML = result.qr;
          document.getElementById("control-output").innerHTML = result.controlMap;

          const s = result.stats;
          const pct = (s.matchRate * 100).toFixed(1);
          document.getElementById("stats-text").textContent =
            `Stats: ${s.matched}/${s.totalDataCheckModules} pixels matched (${pct}%)`;

          downloadBtn.classList.remove("hidden");
        }
      } catch (err) {
        showError("Encoding error: " + err.message);
      } finally {
        generateBtn.disabled = false;
        generateBtn.textContent = "Generate";
      }
    }, 10);
  });

  downloadBtn.addEventListener("click", function () {
    const svg = document.getElementById("qr-output").innerHTML;
    if (!svg) return;
    const blob = new Blob([svg], { type: "image/svg+xml" });
    const url = URL.createObjectURL(blob);
    const a = document.createElement("a");
    a.href = url;
    a.download = "qr-code.svg";
    a.click();
    URL.revokeObjectURL(url);
  });
})();
