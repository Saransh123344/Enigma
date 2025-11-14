// background.js



chrome.runtime.onMessage.addListener((msg, sender, sendResp) => {
  if (msg.type === 'download') {
    const options = {
      url: msg.dataUrl,
      filename: msg.filename || 'image.png',
      saveAs: false
    };
    chrome.downloads.download(options, (id) => {
      if (chrome.runtime.lastError) {
        console.error('Download failed:', chrome.runtime.lastError.message);
        chrome.notifications.create({
          type: "basic",
          iconUrl: "icon48.png",
          title: "Download failed",
          message: chrome.runtime.lastError.message
        });
      }
    });
  } else if (msg.type === 'scanResult') {
    const text = msg.suspicious ? "Suspicious image — contains embedded payload." : "Safe image.";
    chrome.notifications.create({
      type: "basic",
      iconUrl: "icon48.png",
      title: "LSB Scan Result",
      message: text
    });
  } else if (msg.type === 'scanError') {
    chrome.notifications.create({
      type: "basic",
      iconUrl: "icon48.png",
      title: "LSB Scan Error",
      message: msg.error
    });
  }
});
