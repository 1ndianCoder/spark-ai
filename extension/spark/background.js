// Spark AI extension: the toolbar button and ⌘⌃P open the Spark side panel.
chrome.sidePanel.setPanelBehavior({ openPanelOnActionClick: true }).catch(() => {});

chrome.commands.onCommand.addListener((command, tab) => {
  if (command === "open-spark" && tab) chrome.sidePanel.open({ windowId: tab.windowId });
});
