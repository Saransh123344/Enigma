// content_script.js

// Magic must match server
const MAGIC = "STEG";

function dataURLToBlob(durl) {
  const arr = durl.split(',');
  const mime = arr[0].match(/:(.*?);/)[1];
  const bstr = atob(arr[1]);
  let n = bstr.length;
  const u8 = new Uint8Array(n);
  while (n--) u8[n] = bstr.charCodeAt(n);
  return new Blob([u8], { type: mime });
}

function extractLSBFromImageElement(imgEl) {
  return new Promise((resolve, reject) => {
    // draw to canvas
    const img = new Image();
    img.crossOrigin = "anonymous";
    img.onload = () => {
      const canvas = document.createElement('canvas');
      canvas.width = img.naturalWidth;
      canvas.height = img.naturalHeight;
      const ctx = canvas.getContext('2d');
      ctx.drawImage(img, 0, 0);
      const imgData = ctx.getImageData(0, 0, canvas.width, canvas.height).data; // Uint8ClampedArray
      // read bits from R,G,B LSB sequence
      const totalPixels = canvas.width * canvas.height;
      const capacityBits = totalPixels * 3;
      function readBits(nBits) {
        const bytes = new Uint8Array(Math.ceil(nBits / 8));
        for (let i = 0; i < bytes.length; i++) {
          let val = 0;
          for (let j = 0; j < 8; j++) {
            const bitIndex = i * 8 + j;
            if (bitIndex >= nBits) {
              val = (val << (8 - j)); // shift remaining
              break;
            }
            const pixelIndex = Math.floor(bitIndex / 3);
            const channel = bitIndex % 3; // 0->R,1->G,2->B
            const offset = pixelIndex * 4 + channel; // RGBA indexing
            const bit = imgData[offset] & 1;
            val = (val << 1) | bit;
          }
          bytes[i] = val;
        }
        return bytes;
      }
      // read first 8 bytes (64 bits)
      const head = readBits(64);
      if (head.length < 8) return resolve({found:false});
      const magic = String.fromCharCode(...head.slice(0,4));
      if (magic !== MAGIC) return resolve({found:false});
      const len = (head[4]<<24) | (head[5]<<16) | (head[6]<<8) | (head[7]);
      const totalBitsNeeded = (8 + len) * 8;
      if (totalBitsNeeded > capacityBits) return resolve({found:false});
      const all = readBits(totalBitsNeeded);
      const payload = all.slice(8, 8 + len);
      // simple validity check: printable ASCII or UTF-8 bytes
      let validPrintable = true;
      for (let b of payload) {
        if (b === 10 || b === 13) continue;
        if (b < 9 || (b > 13 && b < 32)) { validPrintable = false; break; }
      }
      resolve({found:true, len: len, payload: payload, printable: validPrintable});
    };
    img.onerror = (e) => reject(e);
    // use imgEl.src (should be data URL from our server)
    img.src = imgEl.src;
  });
}

async function handleDownloadClick(e) {
  const btn = e.target.closest('.download-btn');
  if (!btn) return;
  e.preventDefault();
  const dataSrc = btn.dataset.src;
  const fname = btn.dataset.fname || 'image.png';

  // create image element from dataSrc to extract
  const tmpImg = document.createElement('img');
  tmpImg.src = dataSrc;

  try {
    const result = await extractLSBFromImageElement(tmpImg);
    if (result.found) {
      // suspicious
      chrome.runtime.sendMessage({type:'scanResult', suspicious:true, printable: result.printable, len: result.len}, () => {});
      // do not download
    } else {
      // safe -> request background to download
      chrome.runtime.sendMessage({type:'download', dataUrl: dataSrc, filename: fname}, () => {});
    }
  } catch (err) {
    // in doubt, block & notify
    chrome.runtime.sendMessage({type:'scanError', error: String(err)}, () => {});
  }
}

document.addEventListener('click', handleDownloadClick, true);
