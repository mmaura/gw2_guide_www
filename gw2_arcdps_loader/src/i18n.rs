//! Texts shown by the program, one catalogue per language (memoire/conventions.md).
//! What has to follow a change of language is kept as a `Message`, a code and its
//! parameters, and worded only when shown.

use std::collections::{BTreeMap, HashMap};
use std::sync::LazyLock;

use serde::{Deserialize, Serialize};

#[derive(Serialize, Deserialize, Clone, Copy, PartialEq, Eq, Debug, Default)]
pub enum Language {
    #[default]
    French,
    English,
}

impl Language {
    /// BCP 47 code, as written in the settings and in the pages.
    pub fn code(self) -> &'static str {
        match self {
            Language::French => "fr",
            Language::English => "en",
        }
    }
}

/// English for any form of "en", French for everything else, unknown languages included.
fn known(tag: &str) -> Language {
    match tag.split(['-', '_', '.', '@']).next() {
        Some(t) if t.eq_ignore_ascii_case("en") => Language::English,
        _ => Language::French,
    }
}

/// `setting`: "fr", "en", or empty (or "system") to follow the system.
pub fn choose(setting: &str, system: &str) -> Language {
    known(if setting.is_empty() || setting == "system" { system } else { setting })
}

pub fn system_language() -> &'static str {
    static SYSTEM: LazyLock<String> = LazyLock::new(|| sys_locale::get_locale().unwrap_or_default());
    &SYSTEM
}

#[derive(Deserialize)]
#[serde(untagged)]
pub enum Entry {
    Text(String),
    Plural { one: String, other: String },
}

pub type Catalogue = HashMap<String, Entry>;

fn read(content: &str) -> Catalogue {
    serde_json::from_str(content).expect("embedded catalogue") // only a broken build gets here
}

pub const FRENCH: &str = include_str!("../i18n/fr.json");
pub const ENGLISH: &str = include_str!("../i18n/en.json");

pub fn catalogue(language: Language) -> &'static Catalogue {
    static CATALOGUES: LazyLock<[Catalogue; 2]> = LazyLock::new(|| [read(FRENCH), read(ENGLISH)]);
    &CATALOGUES[language as usize]
}

/// The sentence of a key, with its parameters still to be filled.
pub fn text(language: Language, key: &'static str) -> &'static str {
    match catalogue(language).get(key) {
        Some(Entry::Text(t) | Entry::Plural { other: t, .. }) => t,
        None => key,
    }
}

/// Fills the {name} parameters in one pass: a value that looks like a parameter stays as it is.
fn fill(template: &str, parameters: &[(&str, &str)]) -> String {
    let (mut result, mut rest) = (String::new(), template);
    while let Some(start) = rest.find('{') {
        result.push_str(&rest[..start]);
        rest = &rest[start..];
        match parameters.iter().find_map(|(name, value)| Some((rest[1..].strip_prefix(name)?.strip_prefix('}')?, value))) {
            Some((after, value)) => {
                result.push_str(value);
                rest = after;
            }
            None => {
                result.push('{');
                rest = &rest[1..];
            }
        }
    }
    result + rest
}

pub fn translate(language: Language, key: &str, parameters: &[(&str, &str)]) -> String {
    match catalogue(language).get(key) {
        Some(Entry::Text(t) | Entry::Plural { other: t, .. }) => fill(t, parameters),
        None => key.into(),
    }
}

/// French counts 0 and 1 as one, English only 1.
pub fn plural(language: Language, key: &str, count: u32) -> String {
    let single = count == 1 || (count == 0 && language == Language::French);
    match catalogue(language).get(key) {
        Some(Entry::Plural { one, other }) => fill(if single { one } else { other }, &[("count", &count.to_string())]),
        _ => translate(language, key, &[]),
    }
}

/// A text not yet worded. In `state.json`, a plain string is a sentence written by an
/// earlier version, or by the server: it is shown as it is.
#[derive(Serialize, Deserialize, Clone, PartialEq, Debug)]
#[serde(untagged)]
pub enum Message {
    Text(String),
    Coded {
        code: String,
        #[serde(default, skip_serializing_if = "BTreeMap::is_empty")]
        params: BTreeMap<String, Message>,
    },
}

impl Default for Message {
    fn default() -> Message {
        Message::Text(String::new())
    }
}

impl Message {
    pub fn new(code: impl Into<String>) -> Message {
        Message::Coded { code: code.into(), params: BTreeMap::new() }
    }

    pub fn with(mut self, name: &str, value: Message) -> Message {
        if let Message::Coded { params, .. } = &mut self {
            params.insert(name.into(), value);
        }
        self
    }

    pub fn is_empty(&self) -> bool {
        matches!(self, Message::Text(t) if t.is_empty())
    }

    pub fn render(&self, language: Language) -> String {
        match self {
            Message::Text(t) => t.clone(),
            Message::Coded { code, params } => {
                let values: Vec<(&str, String)> = params.iter().map(|(n, v)| (n.as_str(), v.render(language))).collect();
                let values: Vec<(&str, &str)> = values.iter().map(|(n, v)| (*n, v.as_str())).collect();
                // A refusal or a wait whose server code this version does not know.
                let fallback = [("refusal.", "refusal.unknown"), ("wait.", "wait.default")].iter().find(|(start, _)| code.starts_with(start));
                match fallback {
                    Some((_, general)) if !catalogue(language).contains_key(code) => translate(language, general, &values),
                    _ => translate(language, code, &values),
                }
            }
        }
    }
}
