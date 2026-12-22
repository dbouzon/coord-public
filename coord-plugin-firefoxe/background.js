// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: Apache-2.0
browser.action.onClicked.addListener(() => browser.tabs.create({url: browser.runtime.getURL("client.html")}));
