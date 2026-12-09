pub mod help_parser;
pub mod path_env;

use std::collections::HashMap;
use std::fs;
use std::io::{Read, Write};
use std::path::{Component, Path, PathBuf};
use std::process::{Child, Command, Stdio};
use std::sync::atomic::{AtomicBool, AtomicU64, Ordering};
use std::sync::{Arc, Mutex, RwLock};
use std::thread;
use std::time::{Duration, Instant, SystemTime, UNIX_EPOCH};

use serde::{Deserialize, Serialize};
use serde_json::{Map, Value};
use tauri::{AppHandle, Emitter, Manager, RunEvent, State};

use crate::help_parser::{
    parse_accounts_list, parse_command_help, parse_root_flags, parse_root_help, strip_ansi,
    AccountSummary, CommandDetail, CommandSpec, FlagSpec,
};
use crate::path_env::{
    install_dir_to_user_path, is_dir_in_user_path, path_install_supported,
    remove_dir_from_user_path,
};

fn is_false(v: &bool) -> bool {
    !*v
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
pub struct PortableConfig {
    #[serde(skip_serializing_if = "Option::is_none", default)]
    pub portable: Option<bool>,
    #[serde(skip_serializing_if = "String::is_empty", default)]
    pub data_dir: String,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct PortableFileInfo {
    pub name: String,
    pub path: String,
    pub exists: bool,
    pub size: u64,
    #[serde(skip_serializing_if = "String::is_empty", default)]
    pub modified: String,
    #[serde(skip_serializing_if = "is_false", default)]
    pub is_dir: bool,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct InfoResponse {
    pub gui_version: String,
    pub gui_commit: String,
    pub gui_build_date: String,
    pub cli_version: String,
    pub anti_path: String,
    pub anti_found: bool,
    #[serde(skip_serializing_if = "String::is_empty", default)]
    pub anti_error: String,
    pub portable: bool,
    pub portable_root: String,
    pub data_dir: String,
    pub config_path: String,
    pub config: PortableConfig,
    pub files: Vec<PortableFileInfo>,
    pub path_installed: bool,
    #[serde(skip_serializing_if = "String::is_empty", default)]
    pub path_target_dir: String,
    pub path_supported: bool,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct CommandsResponse {
    pub commands: Vec<CommandSpec>,
    #[serde(skip_serializing_if = "Vec::is_empty", default)]
    pub root_flags: Vec<FlagSpec>,
    pub updated_at: String,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct AccountsResponse {
    pub accounts: Vec<AccountSummary>,
    #[serde(skip_serializing_if = "String::is_empty", default)]
    pub raw: String,
    #[serde(skip_serializing_if = "String::is_empty", default)]
    pub error: String,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct RunRequest {
    pub command: String,
    #[serde(default)]
    pub args: Vec<String>,
    #[serde(default)]
    pub flags: Map<String, Value>,
    #[serde(default)]
    pub confirm: bool,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct RunResponse {
    pub job_id: String,
    pub command_line: String,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct StopJobResponse {
    pub stopped: bool,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct OpenFolderResponse {
    pub opened: String,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct ConfigUpdateResponse {
    pub saved: bool,
    pub portable: bool,
    pub portable_root: String,
    pub data_dir: String,
    pub config_path: String,
    pub config: PortableConfig,
    pub files: Vec<PortableFileInfo>,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct PathActionResponse {
    pub installed: bool,
    pub changed: bool,
    pub path_target_dir: String,
    pub message: String,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct JobEventPayload {
    pub job_id: String,
    pub kind: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub text: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub exit_code: Option<i32>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub error: Option<String>,
}

struct InnerState {
    anti_path: String,
    anti_err: String,
    portable_root: String,
    portable_on: bool,
    data_dir: String,
    config: PortableConfig,
}

#[derive(Default)]
struct CommandCache {
    commands: Vec<CommandSpec>,
    cmd_map: HashMap<String, CommandSpec>,
    cmd_details: HashMap<String, CommandDetail>,
    root_flags: Vec<FlagSpec>,
    updated_at: String,
}

struct JobHandle {
    cancelled: Arc<AtomicBool>,
}

pub struct AppBackend {
    inner: RwLock<InnerState>,
    cmd_cache: RwLock<CommandCache>,
    jobs: Mutex<HashMap<String, Arc<JobHandle>>>,
    job_seq: AtomicU64,
}

pub struct AppState(pub Arc<AppBackend>);

impl AppBackend {
    pub fn new() -> Self {
        let (anti_path, anti_err) = match resolve_anti_path() {
            Ok(p) => (p, String::new()),
            Err(e) => (String::new(), e),
        };

        let backend = Self {
            inner: RwLock::new(InnerState {
                anti_path,
                anti_err,
                portable_root: String::new(),
                portable_on: false,
                data_dir: String::new(),
                config: PortableConfig::default(),
            }),
            cmd_cache: RwLock::new(CommandCache::default()),
            jobs: Mutex::new(HashMap::new()),
            job_seq: AtomicU64::new(0),
        };
        backend.refresh_portable_state();
        backend
    }

    pub fn refresh_portable_state(&self) {
        let mut guard = self.inner.write().expect("inner lock poisoned");
        if guard.anti_path.is_empty() {
            if let Ok(p) = resolve_anti_path() {
                guard.anti_path = p;
                guard.anti_err.clear();
            }
        }
        let root = detect_portable_root(&guard.anti_path);
        let cfg_path = Path::new(&root).join("anti-config.json");
        let (cfg, has_cfg) = read_portable_config_file(&cfg_path);
        let (portable_on, data_dir) = resolve_portable_state(&root, &cfg, has_cfg);

        guard.portable_root = root;
        guard.config = cfg;
        guard.portable_on = portable_on;
        guard.data_dir = data_dir;
    }

    fn child_global_args_and_env(&self) -> Result<(String, Vec<String>, Vec<(String, String)>), String> {
        let (anti_path, anti_err, portable_on, data_dir) = {
            let guard = self.inner.read().expect("inner lock poisoned");
            (
                guard.anti_path.clone(),
                guard.anti_err.clone(),
                guard.portable_on,
                guard.data_dir.clone(),
            )
        };

        if anti_path.is_empty() {
            return Err(if anti_err.is_empty() {
                "anti executable not found".to_string()
            } else {
                anti_err
            });
        }

        let mut env_overrides = Vec::new();
        if portable_on && !data_dir.is_empty() {
            env_overrides.push(("ANTI_DATA_DIR".to_string(), data_dir.clone()));
        }

        let (supports_data_dir, supports_portable) = {
            let cache = self.cmd_cache.read().expect("cmd cache lock poisoned");
            (
                cache.root_flags.iter().any(|f| f.name == "data-dir"),
                cache.root_flags.iter().any(|f| f.name == "portable"),
            )
        };

        let mut prefix_args = Vec::new();
        if portable_on {
            if supports_data_dir && !data_dir.is_empty() {
                prefix_args.push("--data-dir".to_string());
                prefix_args.push(data_dir);
            } else if supports_portable {
                prefix_args.push("--portable".to_string());
            }
        }

        Ok((anti_path, prefix_args, env_overrides))
    }

    fn run_raw_anti(&self, args: &[&str], timeout: Duration) -> Result<String, String> {
        let (anti_path, anti_err) = {
            let guard = self.inner.read().expect("inner lock poisoned");
            (guard.anti_path.clone(), guard.anti_err.clone())
        };
        if anti_path.is_empty() {
            return Err(if anti_err.is_empty() {
                "anti executable not found".to_string()
            } else {
                anti_err
            });
        }
        let owned_args: Vec<String> = args.iter().map(|s| (*s).to_string()).collect();
        run_command_combined_timeout(&anti_path, &owned_args, &[], timeout)
    }

    fn run_simple_anti(&self, args: &[&str], timeout: Duration) -> Result<(String, bool), String> {
        let (anti_path, prefix_args, env_overrides) = self.child_global_args_and_env()?;
        let mut full_args = prefix_args;
        full_args.extend(args.iter().map(|s| (*s).to_string()));
        match run_command_combined_timeout_with_status(&anti_path, &full_args, &env_overrides, timeout)
        {
            Ok((out, success)) => Ok((out, success)),
            Err(e) => Err(e),
        }
    }

    pub fn load_commands(&self, force_refresh: bool) -> Result<CommandsResponse, String> {
        if !force_refresh {
            let cache = self.cmd_cache.read().expect("cmd cache lock poisoned");
            if !cache.commands.is_empty() {
                return Ok(CommandsResponse {
                    commands: cache.commands.clone(),
                    root_flags: cache.root_flags.clone(),
                    updated_at: cache.updated_at.clone(),
                });
            }
        }

        let raw_root = self
            .run_raw_anti(&["--help"], Duration::from_secs(10))
            .map_err(|e| format!("failed to execute anti --help: {e}"))?;
        if raw_root.trim().is_empty() {
            return Err("failed to execute anti --help: empty output".to_string());
        }

        let mut specs = parse_root_help(&raw_root);
        let root_flags = parse_root_flags(&raw_root);

        let anti_path = {
            let guard = self.inner.read().expect("inner lock poisoned");
            guard.anti_path.clone()
        };

        // Enrich command specs concurrently (chunks of 6, matching Go implementation).
        let mut details: HashMap<String, CommandDetail> = HashMap::with_capacity(specs.len());
        let names: Vec<String> = specs.iter().map(|s| s.name.clone()).collect();
        for chunk in names.chunks(6) {
            let mut handles = Vec::with_capacity(chunk.len());
            for name in chunk {
                let ap = anti_path.clone();
                let cmd_name = name.clone();
                handles.push(thread::spawn(move || {
                    let args = vec![cmd_name.clone(), "--help".to_string()];
                    let raw_sub = run_command_combined_timeout(&ap, &args, &[], Duration::from_secs(5));
                    (cmd_name, raw_sub)
                }));
            }
            for h in handles {
                if let Ok((cmd_name, Ok(raw_sub))) = h.join() {
                    if !raw_sub.trim().is_empty() {
                        let det = parse_command_help(&cmd_name, &raw_sub);
                        details.insert(cmd_name, det);
                    }
                }
            }
        }

        for spec in &mut specs {
            if let Some(det) = details.get(&spec.name) {
                spec.needs_args = det.needs_args;
                spec.dangerous = det.dangerous;
                spec.long_running = det.long_running;
                if spec.description.is_empty() && !det.description.is_empty() {
                    spec.description = det.description.clone();
                }
            }
        }

        let mut cmd_map = HashMap::with_capacity(specs.len());
        for spec in &specs {
            cmd_map.insert(spec.name.clone(), spec.clone());
        }
        let updated_at = format_utc_rfc3339(SystemTime::now());

        {
            let mut cache = self.cmd_cache.write().expect("cmd cache lock poisoned");
            cache.commands = specs.clone();
            cache.cmd_map = cmd_map;
            cache.cmd_details = details;
            cache.root_flags = root_flags.clone();
            cache.updated_at = updated_at.clone();
        }

        Ok(CommandsResponse {
            commands: specs,
            root_flags,
            updated_at,
        })
    }

    pub fn get_command_detail(&self, name: &str) -> Result<CommandDetail, String> {
        let name = name.trim();
        if name.is_empty() {
            return Err("command name is required".to_string());
        }

        let (known, cached_opt) = {
            let cache = self.cmd_cache.read().expect("cmd cache lock poisoned");
            (
                cache.cmd_map.contains_key(name),
                cache.cmd_details.get(name).cloned(),
            )
        };

        if !known {
            self.load_commands(false)?;
            let cache = self.cmd_cache.read().expect("cmd cache lock poisoned");
            if !cache.cmd_map.contains_key(name) {
                return Err(format!("unknown command \"{name}\""));
            }
            if let Some(det) = cache.cmd_details.get(name) {
                if !det.raw_help.is_empty() {
                    return Ok(det.clone());
                }
            }
        } else if let Some(det) = cached_opt {
            if !det.raw_help.is_empty() {
                return Ok(det);
            }
        }

        let raw = self
            .run_raw_anti(&[name, "--help"], Duration::from_secs(5))
            .map_err(|e| format!("failed to get help for {name}: {e}"))?;
        if raw.trim().is_empty() {
            return Err(format!("failed to get help for {name}: empty output"));
        }

        let det = parse_command_help(name, &raw);
        let mut cache = self.cmd_cache.write().expect("cmd cache lock poisoned");
        cache.cmd_details.insert(name.to_string(), det.clone());
        Ok(det)
    }

    pub fn stop_all_jobs(&self) {
        let handles: Vec<Arc<JobHandle>> = {
            let jobs = self.jobs.lock().expect("jobs lock poisoned");
            jobs.values().cloned().collect()
        };
        for handle in handles {
            handle.cancelled.store(true, Ordering::SeqCst);
        }
    }
}

impl Default for AppBackend {
    fn default() -> Self {
        Self::new()
    }
}

#[tauri::command(rename_all = "snake_case")]
async fn get_info(state: State<'_, AppState>) -> Result<InfoResponse, String> {
    let backend = state.0.clone();
    tauri::async_runtime::spawn_blocking(move || {
        backend.refresh_portable_state();

        let (anti_path, anti_err, portable_on, portable_root, data_dir, config) = {
            let guard = backend.inner.read().expect("inner lock poisoned");
            (
                guard.anti_path.clone(),
                guard.anti_err.clone(),
                guard.portable_on,
                guard.portable_root.clone(),
                guard.data_dir.clone(),
                guard.config.clone(),
            )
        };

        let anti_found = !anti_path.is_empty();
        let cli_version = if anti_found {
            match backend.run_raw_anti(&["--version"], Duration::from_secs(3)) {
                Ok(out) => strip_ansi(&out).trim().to_string(),
                Err(_) => String::new(),
            }
        } else {
            String::new()
        };

        let config_path = Path::new(&portable_root)
            .join("anti-config.json")
            .to_string_lossy()
            .into_owned();
        let files = build_portable_files(&portable_root, &data_dir);
        let path_supported = path_install_supported();

        let path_target_dir = if anti_found {
            Path::new(&anti_path)
                .parent()
                .map(|p| p.to_string_lossy().into_owned())
                .unwrap_or_default()
        } else {
            portable_root.clone()
        };
        let path_installed = if !path_target_dir.is_empty() {
            is_dir_in_user_path(&path_target_dir)
        } else {
            false
        };

        Ok(InfoResponse {
            gui_version: format!("v{}", env!("CARGO_PKG_VERSION")),
            gui_commit: option_env!("ANTI_BUILD_COMMIT")
                .unwrap_or("tauri")
                .to_string(),
            gui_build_date: option_env!("ANTI_BUILD_DATE")
                .unwrap_or("")
                .to_string(),
            cli_version,
            anti_path,
            anti_found,
            anti_error: anti_err,
            portable: portable_on,
            portable_root,
            data_dir,
            config_path,
            config,
            files,
            path_installed,
            path_target_dir,
            path_supported,
        })
    })
    .await
    .map_err(|e| e.to_string())?
}

#[tauri::command(rename_all = "snake_case")]
async fn get_commands(
    state: State<'_, AppState>,
    refresh: Option<bool>,
) -> Result<CommandsResponse, String> {
    let backend = state.0.clone();
    let force = refresh.unwrap_or(false);
    tauri::async_runtime::spawn_blocking(move || backend.load_commands(force))
        .await
        .map_err(|e| e.to_string())?
}

#[tauri::command(rename_all = "snake_case")]
async fn get_command_detail(
    state: State<'_, AppState>,
    name: String,
) -> Result<CommandDetail, String> {
    let backend = state.0.clone();
    tauri::async_runtime::spawn_blocking(move || backend.get_command_detail(&name))
        .await
        .map_err(|e| e.to_string())?
}

#[tauri::command(rename_all = "snake_case")]
async fn get_accounts(state: State<'_, AppState>) -> Result<AccountsResponse, String> {
    let backend = state.0.clone();
    tauri::async_runtime::spawn_blocking(move || {
        match backend.run_simple_anti(&["list"], Duration::from_secs(8)) {
            Ok((out, true)) => {
                let clean = strip_ansi(&out);
                let accounts = parse_accounts_list(&clean);
                Ok(AccountsResponse {
                    accounts,
                    raw: clean,
                    error: String::new(),
                })
            }
            Ok((out, false)) => {
                let clean = strip_ansi(&out);
                Ok(AccountsResponse {
                    accounts: Vec::new(),
                    raw: clean.clone(),
                    error: clean.trim().to_string(),
                })
            }
            Err(e) => Ok(AccountsResponse {
                accounts: Vec::new(),
                raw: String::new(),
                error: e,
            }),
        }
    })
    .await
    .map_err(|e| e.to_string())?
}

#[tauri::command(rename_all = "snake_case")]
async fn run_command(
    app: AppHandle,
    state: State<'_, AppState>,
    command: String,
    args: Option<Vec<String>>,
    flags: Option<Map<String, Value>>,
    confirm: Option<bool>,
) -> Result<RunResponse, String> {
    let backend = state.0.clone();
    let req = RunRequest {
        command: command.trim().to_string(),
        args: args.unwrap_or_default(),
        flags: flags.unwrap_or_default(),
        confirm: confirm.unwrap_or(false),
    };

    if req.command.is_empty() {
        return Err("command is required".to_string());
    }

    let (anti_path, full_args, env_overrides, stdin_input, preview) =
        tauri::async_runtime::spawn_blocking(move || {
            let det = backend.get_command_detail(&req.command)?;
            let (cmd_args, stdin_input) = build_validated_command_args(&det, &req)?;
            let (anti_path, prefix_args, env_overrides) = backend.child_global_args_and_env()?;
            let mut full_args = prefix_args;
            full_args.extend(cmd_args.iter().cloned());
            let preview = format!("anti {}", format_command_preview(&cmd_args));
            Ok::<_, String>((anti_path, full_args, env_overrides, stdin_input, preview))
        })
        .await
        .map_err(|e| e.to_string())??;

    let seq = state.0.job_seq.fetch_add(1, Ordering::SeqCst) + 1;
    let job_id = format!("job-{seq}");
    let cancelled = Arc::new(AtomicBool::new(false));
    let handle = Arc::new(JobHandle {
        cancelled: cancelled.clone(),
    });

    {
        let mut jobs = state.0.jobs.lock().expect("jobs lock poisoned");
        jobs.insert(job_id.clone(), handle);
    }

    let backend_for_job = state.0.clone();
    let job_id_clone = job_id.clone();
    thread::spawn(move || {
        execute_streaming_job(
            app,
            backend_for_job,
            job_id_clone,
            cancelled,
            anti_path,
            full_args,
            env_overrides,
            stdin_input,
        );
    });

    Ok(RunResponse {
        job_id,
        command_line: preview,
    })
}

#[tauri::command(rename_all = "snake_case")]
fn stop_job(state: State<'_, AppState>, job_id: String) -> Result<StopJobResponse, String> {
    let jobs = state.0.jobs.lock().expect("jobs lock poisoned");
    let Some(handle) = jobs.get(&job_id) else {
        return Err("job not found".to_string());
    };
    handle.cancelled.store(true, Ordering::SeqCst);
    Ok(StopJobResponse { stopped: true })
}

#[tauri::command(rename_all = "snake_case")]
fn open_folder(
    state: State<'_, AppState>,
    target: Option<String>,
) -> Result<OpenFolderResponse, String> {
    state.0.refresh_portable_state();
    let (data_dir, portable_root) = {
        let guard = state.0.inner.read().expect("inner lock poisoned");
        (guard.data_dir.clone(), guard.portable_root.clone())
    };

    let mut target_dir = data_dir;
    if target.as_deref() == Some("portable") {
        target_dir = portable_root;
    } else if !Path::new(&target_dir).exists() && Path::new(&portable_root).exists() {
        target_dir = portable_root;
    }

    fs::create_dir_all(&target_dir).map_err(|e| format!("cannot prepare folder: {e}"))?;
    open_path_in_file_manager(&target_dir)
        .map_err(|e| format!("failed to open folder: {e}"))?;

    Ok(OpenFolderResponse { opened: target_dir })
}

#[tauri::command(rename_all = "snake_case")]
fn update_config(
    state: State<'_, AppState>,
    portable: Option<bool>,
    data_dir: Option<String>,
    create_marker: Option<bool>,
) -> Result<ConfigUpdateResponse, String> {
    let root = {
        let guard = state.0.inner.read().expect("inner lock poisoned");
        guard.portable_root.clone()
    };
    let cfg_path = Path::new(&root).join("anti-config.json");

    let (mut current, _) = read_portable_config_file(&cfg_path);
    if let Some(p) = portable {
        current.portable = Some(p);
    }
    if let Some(dir) = data_dir {
        let cleaned = dir.trim();
        current.data_dir = if cleaned.is_empty() {
            "data".to_string()
        } else {
            cleaned.to_string()
        };
    } else if current.data_dir.trim().is_empty() {
        current.data_dir = "data".to_string();
    }

    write_json_file_atomic(&cfg_path, &current)
        .map_err(|e| format!("failed to write anti-config.json: {e}"))?;

    if let Some(marker) = create_marker {
        let marker_path = Path::new(&root).join("anti.portable");
        if marker {
            let _ = fs::write(&marker_path, b"");
        } else {
            let _ = fs::remove_file(&marker_path);
        }
    }

    if current.portable == Some(true) {
        let target_data = if Path::new(&current.data_dir).is_absolute() {
            PathBuf::from(&current.data_dir)
        } else {
            Path::new(&root).join(&current.data_dir)
        };
        let _ = fs::create_dir_all(target_data);
    }

    state.0.refresh_portable_state();
    let guard = state.0.inner.read().expect("inner lock poisoned");
    Ok(ConfigUpdateResponse {
        saved: true,
        portable: guard.portable_on,
        portable_root: guard.portable_root.clone(),
        data_dir: guard.data_dir.clone(),
        config_path: cfg_path.to_string_lossy().into_owned(),
        config: guard.config.clone(),
        files: build_portable_files(&guard.portable_root, &guard.data_dir),
    })
}

#[tauri::command(rename_all = "snake_case")]
fn install_path(state: State<'_, AppState>) -> Result<PathActionResponse, String> {
    state.0.refresh_portable_state();
    let target_dir = {
        let guard = state.0.inner.read().expect("inner lock poisoned");
        if !guard.anti_path.is_empty() {
            Path::new(&guard.anti_path)
                .parent()
                .map(|p| p.to_string_lossy().into_owned())
                .unwrap_or_default()
        } else {
            guard.portable_root.clone()
        }
    };

    if target_dir.trim().is_empty() {
        return Err("PATH'e eklenecek klasör bulunamadı".to_string());
    }

    let changed = install_dir_to_user_path(&target_dir)?;
    let message = if changed {
        "Kullanıcı PATH ortam değişkenine eklendi. Açık terminalleri yeniden başlatarak her yerden 'anti' yazabilirsiniz.".to_string()
    } else {
        "Zaten kullanıcı PATH ortam değişkeninde tanımlı.".to_string()
    };

    Ok(PathActionResponse {
        installed: true,
        changed,
        path_target_dir: target_dir,
        message,
    })
}

#[tauri::command(rename_all = "snake_case")]
fn uninstall_path(state: State<'_, AppState>) -> Result<PathActionResponse, String> {
    state.0.refresh_portable_state();
    let target_dir = {
        let guard = state.0.inner.read().expect("inner lock poisoned");
        if !guard.anti_path.is_empty() {
            Path::new(&guard.anti_path)
                .parent()
                .map(|p| p.to_string_lossy().into_owned())
                .unwrap_or_default()
        } else {
            guard.portable_root.clone()
        }
    };

    if target_dir.trim().is_empty() {
        return Err("PATH'ten kaldırılacak klasör bulunamadı".to_string());
    }

    let changed = remove_dir_from_user_path(&target_dir)?;
    let message = if changed {
        "Kullanıcı PATH ortam değişkeninden kaldırıldı. Değişiklik yeni açılacak terminallerde geçerli olur.".to_string()
    } else {
        "Zaten kullanıcı PATH ortam değişkeninde bulunmuyordu.".to_string()
    };

    Ok(PathActionResponse {
        installed: false,
        changed,
        path_target_dir: target_dir,
        message,
    })
}

pub fn build_validated_command_args(
    det: &CommandDetail,
    req: &RunRequest,
) -> Result<(Vec<String>, String), String> {
    let mut args = vec![det.name.clone()];
    let mut stdin = String::new();

    let mut flag_map: HashMap<&str, &FlagSpec> = HashMap::with_capacity(det.flags.len());
    for f in &det.flags {
        flag_map.insert(f.name.as_str(), f);
    }

    let mut flag_keys: Vec<&String> = req.flags.keys().collect();
    flag_keys.sort();

    let mut yes_passed = false;
    for k in flag_keys {
        let spec = flag_map
            .get(k.as_str())
            .ok_or_else(|| format!("unknown flag \"{k}\" for command \"{}\"", det.name))?;
        if k == "help" || k == "version" {
            continue;
        }
        let val = &req.flags[k];
        if val.is_null() {
            continue;
        }
        if spec.flag_type == "bool" {
            let b = val
                .as_bool()
                .ok_or_else(|| format!("flag --{k} expects boolean value"))?;
            if b {
                args.push(format!("--{k}"));
                if k == "yes" {
                    yes_passed = true;
                }
            } else if spec.default == "true" {
                args.push(format!("--{k}=false"));
            }
            continue;
        }

        let str_val = stringify_flag_value(val);
        if str_val.contains('\0') {
            return Err(format!("flag --{k} contains invalid null byte"));
        }
        if str_val.trim().is_empty() {
            continue;
        }
        args.push(format!("--{k}"));
        args.push(str_val);
    }

    if req.confirm {
        if flag_map.contains_key("yes") {
            if !yes_passed {
                args.push("--yes".to_string());
            }
        } else if det.dangerous {
            stdin = "y\n".to_string();
        }
    }

    let mut pos_args = req.args.clone();
    while let Some(last) = pos_args.last() {
        if last.trim().is_empty() {
            pos_args.pop();
        } else {
            break;
        }
    }
    for (i, p) in pos_args.iter().enumerate() {
        if p.contains('\0') {
            return Err(format!("argument #{} contains invalid null byte", i + 1));
        }
        if p.trim().is_empty() {
            return Err(format!(
                "argument #{} cannot be empty when later arguments are provided",
                i + 1
            ));
        }
        args.push(p.clone());
    }

    Ok((args, stdin))
}

fn stringify_flag_value(v: &Value) -> String {
    match v {
        Value::String(s) => s.clone(),
        Value::Number(n) => n.to_string(),
        Value::Bool(b) => b.to_string(),
        other => other.to_string(),
    }
}

fn format_command_preview(args: &[String]) -> String {
    args.iter()
        .map(|a| {
            if a.contains(' ') || a.contains('\t') || a.contains('"') {
                format!("{a:?}")
            } else {
                a.clone()
            }
        })
        .collect::<Vec<_>>()
        .join(" ")
}

#[cfg(windows)]
fn configure_no_window(cmd: &mut Command) {
    use std::os::windows::process::CommandExt;
    cmd.creation_flags(0x0800_0000);
}

#[cfg(not(windows))]
fn configure_no_window(_cmd: &mut Command) {}

fn open_path_in_file_manager(dir: &str) -> Result<(), String> {
    #[cfg(target_os = "windows")]
    {
        Command::new("explorer.exe")
            .arg(dir)
            .spawn()
            .map_err(|e| e.to_string())?;
    }
    #[cfg(target_os = "macos")]
    {
        Command::new("open")
            .arg(dir)
            .spawn()
            .map_err(|e| e.to_string())?;
    }
    #[cfg(all(not(target_os = "windows"), not(target_os = "macos")))]
    {
        Command::new("xdg-open")
            .arg(dir)
            .spawn()
            .map_err(|e| e.to_string())?;
    }
    Ok(())
}

fn run_command_combined_timeout(
    bin: &str,
    args: &[String],
    env_overrides: &[(String, String)],
    timeout: Duration,
) -> Result<String, String> {
    let (out, _ok) = run_command_combined_timeout_with_status(bin, args, env_overrides, timeout)?;
    Ok(out)
}

fn run_command_combined_timeout_with_status(
    bin: &str,
    args: &[String],
    env_overrides: &[(String, String)],
    timeout: Duration,
) -> Result<(String, bool), String> {
    let mut cmd = Command::new(bin);
    cmd.args(args)
        .stdin(Stdio::null())
        .stdout(Stdio::piped())
        .stderr(Stdio::piped());
    for (k, v) in env_overrides {
        cmd.env(k, v);
    }
    configure_no_window(&mut cmd);

    let mut child = cmd.spawn().map_err(|e| e.to_string())?;
    let stdout = child.stdout.take();
    let stderr = child.stderr.take();

    let out_handle = thread::spawn(move || -> Vec<u8> {
        let mut buf = Vec::new();
        if let Some(mut r) = stdout {
            let _ = r.read_to_end(&mut buf);
        }
        buf
    });
    let err_handle = thread::spawn(move || -> Vec<u8> {
        let mut buf = Vec::new();
        if let Some(mut r) = stderr {
            let _ = r.read_to_end(&mut buf);
        }
        buf
    });

    let deadline = Instant::now() + timeout;
    let status = loop {
        match child.try_wait() {
            Ok(Some(status)) => break Ok(status),
            Ok(None) => {
                if Instant::now() >= deadline {
                    let _ = child.kill();
                    let _ = child.wait();
                    break Err("command timed out".to_string());
                }
                thread::sleep(Duration::from_millis(20));
            }
            Err(e) => break Err(e.to_string()),
        }
    };

    let out_bytes = out_handle.join().unwrap_or_default();
    let err_bytes = err_handle.join().unwrap_or_default();

    let mut combined = String::from_utf8_lossy(&out_bytes).into_owned();
    if !err_bytes.is_empty() {
        combined.push_str(&String::from_utf8_lossy(&err_bytes));
    }

    match status {
        Ok(st) => Ok((combined, st.success())),
        Err(e) => {
            if combined.trim().is_empty() {
                Err(e)
            } else {
                Ok((combined, false))
            }
        }
    }
}

#[allow(clippy::too_many_arguments)]
fn execute_streaming_job(
    app: AppHandle,
    backend: Arc<AppBackend>,
    job_id: String,
    cancelled: Arc<AtomicBool>,
    anti_path: String,
    full_args: Vec<String>,
    env_overrides: Vec<(String, String)>,
    stdin_input: String,
) {
    let mut cmd = Command::new(&anti_path);
    cmd.args(&full_args)
        .stdout(Stdio::piped())
        .stderr(Stdio::piped());
    if stdin_input.is_empty() {
        cmd.stdin(Stdio::null());
    } else {
        cmd.stdin(Stdio::piped());
    }
    for (k, v) in &env_overrides {
        cmd.env(k, v);
    }
    configure_no_window(&mut cmd);

    let mut child: Child = match cmd.spawn() {
        Ok(c) => c,
        Err(e) => {
            emit_job_output(&app, &job_id, format!("Failed to start process: {e}\n"));
            emit_job_done(&app, &job_id, -1, Some(e.to_string()));
            remove_job_handle(&backend, &job_id);
            return;
        }
    };

    if !stdin_input.is_empty() {
        if let Some(mut stdin) = child.stdin.take() {
            let _ = stdin.write_all(stdin_input.as_bytes());
        }
    }

    let stdout = child.stdout.take();
    let stderr = child.stderr.take();

    let app_out = app.clone();
    let id_out = job_id.clone();
    let out_thread = thread::spawn(move || {
        if let Some(r) = stdout {
            stream_reader_to_events(r, &app_out, &id_out);
        }
    });

    let app_err = app.clone();
    let id_err = job_id.clone();
    let err_thread = thread::spawn(move || {
        if let Some(r) = stderr {
            stream_reader_to_events(r, &app_err, &id_err);
        }
    });

    let mut was_cancelled = false;
    let status_res = loop {
        if cancelled.load(Ordering::Acquire) {
            was_cancelled = true;
            let _ = child.kill();
            break child.wait();
        }
        match child.try_wait() {
            Ok(Some(st)) => break Ok(st),
            Ok(None) => thread::sleep(Duration::from_millis(30)),
            Err(e) => break Err(e),
        }
    };

    let _ = out_thread.join();
    let _ = err_thread.join();

    let (exit_code, err_msg) = match status_res {
        Ok(st) => {
            let code = st.code().unwrap_or(-1);
            if was_cancelled {
                (code, Some("stopped".to_string()))
            } else if st.success() {
                (0, None)
            } else {
                (code, Some(format!("exit status {code}")))
            }
        }
        Err(e) => (-1, Some(e.to_string())),
    };

    emit_job_done(&app, &job_id, exit_code, err_msg);
    remove_job_handle(&backend, &job_id);
}

fn remove_job_handle(backend: &Arc<AppBackend>, job_id: &str) {
    let mut jobs = backend.jobs.lock().expect("jobs lock poisoned");
    jobs.remove(job_id);
}

fn stream_reader_to_events<R: Read>(mut reader: R, app: &AppHandle, job_id: &str) {
    let mut buf = [0u8; 4096];
    let mut pending = Vec::<u8>::new();

    loop {
        match reader.read(&mut buf) {
            Ok(0) => break,
            Ok(n) => {
                pending.extend_from_slice(&buf[..n]);
                let valid_len = utf8_valid_prefix_len(&pending);
                if valid_len > 0 {
                    let text = String::from_utf8_lossy(&pending[..valid_len]).into_owned();
                    emit_cleaned_chunk(app, job_id, &text);
                    pending.drain(..valid_len);
                }
            }
            Err(_) => break,
        }
    }

    if !pending.is_empty() {
        let text = String::from_utf8_lossy(&pending).into_owned();
        emit_cleaned_chunk(app, job_id, &text);
    }
}

fn utf8_valid_prefix_len(bytes: &[u8]) -> usize {
    match std::str::from_utf8(bytes) {
        Ok(_) => bytes.len(),
        Err(err) => {
            if err.error_len().is_none() {
                // Incomplete multi-byte sequence at the end; hold it for the next read.
                err.valid_up_to()
            } else {
                // Invalid byte sequence; flush all so lossy conversion handles it.
                bytes.len()
            }
        }
    }
}

fn emit_cleaned_chunk(app: &AppHandle, job_id: &str, chunk: &str) {
    const CLEAR_MARKER: &str = "\x1b[2J";
    let mut first = true;
    for part in chunk.split(CLEAR_MARKER) {
        if !first {
            let _ = app.emit(
                "job-event",
                JobEventPayload {
                    job_id: job_id.to_string(),
                    kind: "clear".to_string(),
                    text: None,
                    exit_code: None,
                    error: None,
                },
            );
        }
        first = false;
        let clean = strip_ansi(part);
        if !clean.is_empty() {
            emit_job_output(app, job_id, clean);
        }
    }
}

fn emit_job_output(app: &AppHandle, job_id: &str, text: String) {
    let _ = app.emit(
        "job-event",
        JobEventPayload {
            job_id: job_id.to_string(),
            kind: "output".to_string(),
            text: Some(text),
            exit_code: None,
            error: None,
        },
    );
}

fn emit_job_done(app: &AppHandle, job_id: &str, exit_code: i32, error: Option<String>) {
    let _ = app.emit(
        "job-event",
        JobEventPayload {
            job_id: job_id.to_string(),
            kind: "done".to_string(),
            text: None,
            exit_code: Some(exit_code),
            error,
        },
    );
}

fn resolve_anti_path() -> Result<String, String> {
    let exe_name = if cfg!(windows) { "anti.exe" } else { "anti" };

    if let Ok(explicit) = std::env::var("ANTI_CLI_PATH") {
        let trimmed = explicit.trim();
        if !trimmed.is_empty() {
            let p = PathBuf::from(trimmed);
            if p.is_file() {
                return Ok(canonical_or_clean(&p));
            }
        }
    }

    if let Ok(self_exe) = std::env::current_exe() {
        if let Some(dir) = self_exe.parent() {
            let candidate = dir.join(exe_name);
            if candidate.is_file() {
                return Ok(canonical_or_clean(&candidate));
            }
        }
    }

    if let Some(path_os) = std::env::var_os("PATH") {
        for dir in std::env::split_paths(&path_os) {
            for name in [exe_name, "anti"] {
                let candidate = dir.join(name);
                if candidate.is_file() {
                    return Ok(canonical_or_clean(&candidate));
                }
            }
        }
    }

    if let Ok(cwd) = std::env::current_dir() {
        for base in [Some(cwd.as_path()), cwd.parent()] {
            if let Some(dir) = base {
                let candidate = dir.join(exe_name);
                if candidate.is_file() {
                    return Ok(canonical_or_clean(&candidate));
                }
            }
        }
    }

    Err(format!(
        "could not locate {exe_name} next to anti desktop or in PATH"
    ))
}

fn canonical_or_clean(p: &Path) -> String {
    if let Ok(abs) = std::fs::canonicalize(p) {
        let s = abs.to_string_lossy().into_owned();
        #[cfg(windows)]
        if let Some(stripped) = s.strip_prefix(r"\\?\") {
            return stripped.to_string();
        }
        return s;
    }
    clean_path(p).to_string_lossy().into_owned()
}

fn detect_portable_root(anti_path: &str) -> String {
    let exe_dir = std::env::current_exe()
        .ok()
        .and_then(|p| p.parent().map(|d| d.to_string_lossy().into_owned()))
        .or_else(|| {
            std::env::current_dir()
                .ok()
                .map(|d| d.to_string_lossy().into_owned())
        })
        .unwrap_or_default();

    if !exe_dir.is_empty() && has_portable_artifacts(Path::new(&exe_dir)) {
        return exe_dir;
    }
    if !anti_path.is_empty() {
        if let Some(anti_dir) = Path::new(anti_path).parent() {
            if has_portable_artifacts(anti_dir) {
                return anti_dir.to_string_lossy().into_owned();
            }
        }
    }
    if !exe_dir.is_empty() {
        return exe_dir;
    }
    if !anti_path.is_empty() {
        if let Some(anti_dir) = Path::new(anti_path).parent() {
            return anti_dir.to_string_lossy().into_owned();
        }
    }
    ".".to_string()
}

fn has_portable_artifacts(dir: &Path) -> bool {
    ["anti-config.json", "anti.portable", "data"]
        .iter()
        .any(|name| dir.join(name).exists())
}

fn read_portable_config_file(path: &Path) -> (PortableConfig, bool) {
    let Ok(bytes) = fs::read(path) else {
        return (PortableConfig::default(), false);
    };
    let trimmed = bytes.strip_prefix(&[0xEF, 0xBB, 0xBF]).unwrap_or(&bytes);
    match serde_json::from_slice::<PortableConfig>(trimmed) {
        Ok(cfg) => (cfg, true),
        Err(_) => (PortableConfig::default(), true),
    }
}

pub fn resolve_portable_state(root: &str, cfg: &PortableConfig, has_cfg: bool) -> (bool, String) {
    let root_path = Path::new(root);

    let resolve_cfg_data_dir = || {
        let rel = cfg.data_dir.trim();
        let rel = if rel.is_empty() { "data" } else { rel };
        let p = Path::new(rel);
        let joined = if p.is_absolute() {
            p.to_path_buf()
        } else {
            root_path.join(p)
        };
        clean_path(&joined).to_string_lossy().into_owned()
    };

    if has_cfg {
        if cfg.portable == Some(false) {
            return (false, standard_data_dir());
        }
        return (true, resolve_cfg_data_dir());
    }

    let markers = [
        root_path.join("anti.portable"),
        root_path.join("data").join("cloud_accounts.db"),
        root_path.join("data").join(".mk"),
    ];
    if markers.iter().any(|m| m.exists()) || root_path.join("data").is_dir() {
        return (true, root_path.join("data").to_string_lossy().into_owned());
    }
    if root_path.join("cloud_accounts.db").exists() {
        return (true, root.to_string());
    }

    (false, standard_data_dir())
}

fn standard_data_dir() -> String {
    for key in [
        "ANTI_DATA_DIR",
        "AGYRED_DATA_DIR",
        "AGM_DATA_DIR",
        "ANTIGRAVITY_AGENT_DIR",
    ] {
        if let Ok(v) = std::env::var(key) {
            let trimmed = v.trim();
            if !trimmed.is_empty() {
                return clean_path(Path::new(trimmed))
                    .to_string_lossy()
                    .into_owned();
            }
        }
    }

    if let Some(home) = user_home_dir() {
        return clean_path(&home)
            .join(".antigravity-agent")
            .to_string_lossy()
            .into_owned();
    }

    std::env::temp_dir()
        .join(".antigravity-agent")
        .to_string_lossy()
        .into_owned()
}

fn user_home_dir() -> Option<PathBuf> {
    #[cfg(windows)]
    {
        if let Ok(p) = std::env::var("USERPROFILE") {
            if !p.trim().is_empty() {
                return Some(PathBuf::from(p.trim()));
            }
        }
    }
    if let Ok(h) = std::env::var("HOME") {
        if !h.trim().is_empty() {
            return Some(PathBuf::from(h.trim()));
        }
    }
    None
}

fn build_portable_files(root: &str, data_dir: &str) -> Vec<PortableFileInfo> {
    let root_p = Path::new(root);
    let data_p = Path::new(data_dir);
    let data_prefix = match relative_subpath(root_p, data_p) {
        Some(rel) if !rel.is_empty() => format!("{}/", rel.replace('\\', "/")),
        _ => "data/".to_string(),
    };

    let targets = [
        ("anti-config.json".to_string(), root_p.join("anti-config.json")),
        ("anti.portable".to_string(), root_p.join("anti.portable")),
        (
            format!("{data_prefix}cloud_accounts.db"),
            data_p.join("cloud_accounts.db"),
        ),
        (format!("{data_prefix}.mk"), data_p.join(".mk")),
        (format!("{data_prefix}aliases.json"), data_p.join("aliases.json")),
    ];

    targets
        .into_iter()
        .map(|(name, path)| {
            let path_str = path.to_string_lossy().into_owned();
            match fs::metadata(&path) {
                Ok(meta) => {
                    let modified = meta
                        .modified()
                        .map(format_utc_rfc3339)
                        .unwrap_or_default();
                    PortableFileInfo {
                        name,
                        path: path_str,
                        exists: true,
                        size: meta.len(),
                        modified,
                        is_dir: meta.is_dir(),
                    }
                }
                Err(_) => PortableFileInfo {
                    name,
                    path: path_str,
                    exists: false,
                    size: 0,
                    modified: String::new(),
                    is_dir: false,
                },
            }
        })
        .collect()
}

fn relative_subpath(base: &Path, target: &Path) -> Option<String> {
    let rel = target.strip_prefix(base).ok()?;
    let s = rel.to_string_lossy().into_owned();
    if s.is_empty() || s == "." || s.starts_with("..") {
        None
    } else {
        Some(s)
    }
}

fn write_json_file_atomic<T: Serialize>(path: &Path, val: &T) -> std::io::Result<()> {
    if let Some(parent) = path.parent() {
        fs::create_dir_all(parent)?;
    }
    let mut data = serde_json::to_vec_pretty(val)
        .map_err(|e| std::io::Error::new(std::io::ErrorKind::InvalidData, e))?;
    data.push(b'\n');

    let mut tmp = path.as_os_str().to_os_string();
    tmp.push(".tmp");
    let tmp_path = PathBuf::from(tmp);

    fs::write(&tmp_path, &data)?;
    if let Err(e) = fs::rename(&tmp_path, path) {
        let _ = fs::remove_file(&tmp_path);
        return Err(e);
    }
    Ok(())
}

fn clean_path(path: &Path) -> PathBuf {
    let mut out = PathBuf::new();
    for comp in path.components() {
        match comp {
            Component::CurDir => {}
            Component::ParentDir => {
                if !out.pop() {
                    out.push(comp);
                }
            }
            _ => out.push(comp),
        }
    }
    if out.as_os_str().is_empty() {
        PathBuf::from(".")
    } else {
        out
    }
}

/// Formats a `SystemTime` as `YYYY-MM-DDTHH:MM:SSZ` without external crates.
pub fn format_utc_rfc3339(t: SystemTime) -> String {
    let secs = t
        .duration_since(UNIX_EPOCH)
        .map(|d| d.as_secs() as i64)
        .unwrap_or(0);
    let days = secs.div_euclid(86_400);
    let rem = secs.rem_euclid(86_400);
    let hour = rem / 3600;
    let minute = (rem % 3600) / 60;
    let second = rem % 60;

    // Howard Hinnant's civil-from-days algorithm
    let z = days + 719_468;
    let era = if z >= 0 { z } else { z - 146_096 } / 146_097;
    let doe = (z - era * 146_097) as u64;
    let yoe = (doe - doe / 1460 + doe / 36524 - doe / 146_096) / 365;
    let y = yoe as i64 + era * 400;
    let doy = doe - (365 * yoe + yoe / 4 - yoe / 100);
    let mp = (5 * doy + 2) / 153;
    let day = doy - (153 * mp + 2) / 5 + 1;
    let month = if mp < 10 { mp + 3 } else { mp - 9 };
    let year = y + if month <= 2 { 1 } else { 0 };

    format!("{year:04}-{month:02}-{day:02}T{hour:02}:{minute:02}:{second:02}Z")
}

#[cfg_attr(mobile, tauri::mobile_entry_point)]
pub fn run() {
    let backend = Arc::new(AppBackend::new());
    let app = tauri::Builder::default()
        .manage(AppState(backend.clone()))
        .invoke_handler(tauri::generate_handler![
            get_info,
            get_commands,
            get_command_detail,
            get_accounts,
            run_command,
            stop_job,
            open_folder,
            update_config,
            install_path,
            uninstall_path,
        ])
        .build(tauri::generate_context!())
        .expect("error while building tauri application");

    app.run(move |app_handle, event| {
        if let RunEvent::Exit = event {
            let state = app_handle.state::<AppState>();
            state.0.stop_all_jobs();
        }
    });
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn test_format_utc_rfc3339() {
        assert_eq!(format_utc_rfc3339(UNIX_EPOCH), "1970-01-01T00:00:00Z");
        let ts = UNIX_EPOCH + Duration::from_secs(1_700_000_000);
        assert_eq!(format_utc_rfc3339(ts), "2023-11-14T22:13:20Z");
    }

    #[test]
    fn test_build_validated_command_args() {
        let detail = CommandDetail {
            name: "remove".to_string(),
            description: "Delete account".to_string(),
            usage: "anti remove <email> [flags]".to_string(),
            aliases: vec![],
            args: vec![ArgSpec {
                name: "email".to_string(),
                required: true,
                raw: "<email>".to_string(),
            }],
            flags: vec![FlagSpec {
                name: "yes".to_string(),
                shorthand: "y".to_string(),
                flag_type: "bool".to_string(),
                default: String::new(),
                description: "Skip confirm".to_string(),
                options: vec![],
                global: false,
            }],
            subcommands: vec![],
            needs_args: true,
            dangerous: true,
            long_running: false,
            raw_help: "help".to_string(),
        };

        let req = RunRequest {
            command: "remove".to_string(),
            args: vec!["alice@example.com".to_string(), String::new()],
            flags: Map::new(),
            confirm: true,
        };
        let (args, stdin) = build_validated_command_args(&detail, &req).unwrap();
        assert_eq!(args, vec!["remove", "--yes", "alice@example.com"]);
        assert!(stdin.is_empty());

        let mut bad_flags = Map::new();
        bad_flags.insert("unknown".to_string(), Value::Bool(true));
        let bad_req = RunRequest {
            command: "remove".to_string(),
            args: vec!["alice@example.com".to_string()],
            flags: bad_flags,
            confirm: false,
        };
        assert!(build_validated_command_args(&detail, &bad_req).is_err());
    }
}
