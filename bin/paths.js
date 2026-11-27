"use strict";

import os from "node:os";
import path from "node:path";

export const DATA_ROOT_NAME = ".byteplus-postgresql";
export const DATA_ROOT = path.join(os.homedir(), DATA_ROOT_NAME);
export const CACHE_ROOT = path.join(DATA_ROOT, "cache");
export const CONFIG_ROOT = path.join(DATA_ROOT, "config");
