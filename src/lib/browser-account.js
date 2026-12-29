// The account and the session shared by all the scripts of a page.
import { HISTORY_API, PROGRAM_PORT } from "../config.js";
import { createAccount, openStorage } from "./account.js";
import { createGuilds } from "./guilds.js";
import { absoluteApi, createHistoryClient } from "./history.js";

export const storage = openStorage(() => localStorage, () => sessionStorage);
const callApi = fetch.bind(window);
export const account = createAccount({ fetch: callApi, storage, online: () => navigator.onLine });
export const guilds = createGuilds({ fetch: callApi });
// Null if the site is generated without a history server.
export const historyClient = HISTORY_API
  ? createHistoryClient({ api: absoluteApi(HISTORY_API, location.origin), fetch: callApi, storage, account, programPort: PROGRAM_PORT })
  : null;
