-- trashed folgt immer aus rel_path (Datei liegt direkt in einem Ordner .Trash);
-- orig_name ist der Dateiname vor einer Nummerierung im Papierkorb.
ALTER TABLE videos ADD COLUMN trashed INTEGER NOT NULL DEFAULT 0;
ALTER TABLE videos ADD COLUMN orig_name TEXT NOT NULL DEFAULT '';
