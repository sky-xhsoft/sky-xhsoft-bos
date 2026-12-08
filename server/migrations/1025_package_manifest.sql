-- G9: no fixed system form, field or directory IDs. Entries are versioned with
-- their manifest. Target IDs and installation state never enter the publication.
CREATE TABLE public.sys_package_manifest (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    sys_client_id bigint NOT NULL,
    package_key text NOT NULL,
    version integer NOT NULL CHECK (version > 0),
    manifest jsonb NOT NULL,
    UNIQUE (sys_client_id, package_key, version)
);
CREATE TABLE public.bos_package_install (
    client_id bigint NOT NULL,
    package_key text NOT NULL,
    version integer NOT NULL,
    digest text NOT NULL,
    PRIMARY KEY (client_id, package_key)
);
CREATE TABLE public.bos_package_item (
    scope_id bigint NOT NULL,
    package_key text NOT NULL,
    stable_key text NOT NULL,
    kind text NOT NULL,
    local_id bigint NOT NULL,
    applied jsonb NOT NULL,
    PRIMARY KEY (scope_id, package_key, stable_key)
);
