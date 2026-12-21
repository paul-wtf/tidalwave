-- +goose Up
--
-- PostgreSQL database dump
--


-- Dumped from database version 16.16
-- Dumped by pg_dump version 16.16

SET statement_timeout = 0;
SET lock_timeout = 0;
SET idle_in_transaction_session_timeout = 0;
SET client_encoding = 'UTF8';
SET standard_conforming_strings = on;
SET check_function_bodies = false;
SET xmloption = content;
SET client_min_messages = warning;
SET row_security = off;

SET default_tablespace = '';

SET default_table_access_method = heap;

--
-- Name: album_art; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.album_art (
    id integer NOT NULL,
    artist text NOT NULL,
    album text NOT NULL,
    image_url text,
    fetched_at timestamp with time zone DEFAULT now() NOT NULL,
    mbid character varying(36),
    track_count integer,
    sources_asked text[] DEFAULT '{}'::text[] NOT NULL
);


--
-- Name: album_art_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

CREATE SEQUENCE public.album_art_id_seq
    AS integer
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


--
-- Name: album_art_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: -
--

ALTER SEQUENCE public.album_art_id_seq OWNED BY public.album_art.id;


--
-- Name: album_merges; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.album_merges (
    id integer NOT NULL,
    user_id integer NOT NULL,
    artist text NOT NULL,
    variant text NOT NULL,
    canonical text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL
);


--
-- Name: album_merges_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

CREATE SEQUENCE public.album_merges_id_seq
    AS integer
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


--
-- Name: album_merges_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: -
--

ALTER SEQUENCE public.album_merges_id_seq OWNED BY public.album_merges.id;


--
-- Name: album_years; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.album_years (
    id integer NOT NULL,
    artist text NOT NULL,
    album text NOT NULL,
    year integer,
    fetched_at timestamp with time zone DEFAULT now() NOT NULL
);


--
-- Name: album_years_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

CREATE SEQUENCE public.album_years_id_seq
    AS integer
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


--
-- Name: album_years_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: -
--

ALTER SEQUENCE public.album_years_id_seq OWNED BY public.album_years.id;


--
-- Name: allowlist_entries; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.allowlist_entries (
    id integer NOT NULL,
    email character varying(255) NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL
);


--
-- Name: allowlist_entries_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

CREATE SEQUENCE public.allowlist_entries_id_seq
    AS integer
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


--
-- Name: allowlist_entries_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: -
--

ALTER SEQUENCE public.allowlist_entries_id_seq OWNED BY public.allowlist_entries.id;


--
-- Name: artist_merges; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.artist_merges (
    id integer NOT NULL,
    user_id integer NOT NULL,
    variant text NOT NULL,
    canonical text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL
);


--
-- Name: artist_merges_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

CREATE SEQUENCE public.artist_merges_id_seq
    AS integer
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


--
-- Name: artist_merges_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: -
--

ALTER SEQUENCE public.artist_merges_id_seq OWNED BY public.artist_merges.id;


--
-- Name: artist_tags; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.artist_tags (
    id integer NOT NULL,
    artist text NOT NULL,
    tags text[] NOT NULL,
    fetched_at timestamp with time zone DEFAULT now() NOT NULL,
    sources_asked text[] DEFAULT '{}'::text[] NOT NULL
);


--
-- Name: artist_tags_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

CREATE SEQUENCE public.artist_tags_id_seq
    AS integer
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


--
-- Name: artist_tags_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: -
--

ALTER SEQUENCE public.artist_tags_id_seq OWNED BY public.artist_tags.id;


--
-- Name: compare_invites; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.compare_invites (
    id integer NOT NULL,
    token character varying(43) NOT NULL,
    user_id integer NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    revoked_at timestamp with time zone,
    accepted_at timestamp with time zone
);


--
-- Name: compare_invites_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

CREATE SEQUENCE public.compare_invites_id_seq
    AS integer
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


--
-- Name: compare_invites_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: -
--

ALTER SEQUENCE public.compare_invites_id_seq OWNED BY public.compare_invites.id;


--
-- Name: compare_pairs; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.compare_pairs (
    id integer NOT NULL,
    low_user_id integer NOT NULL,
    high_user_id integer NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT ck_compare_pair_order CHECK ((low_user_id < high_user_id))
);


--
-- Name: compare_pairs_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

CREATE SEQUENCE public.compare_pairs_id_seq
    AS integer
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


--
-- Name: compare_pairs_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: -
--

ALTER SEQUENCE public.compare_pairs_id_seq OWNED BY public.compare_pairs.id;


--
-- Name: imports; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.imports (
    id integer NOT NULL,
    user_id integer NOT NULL,
    filename text NOT NULL,
    source character varying(16),
    status character varying(16) NOT NULL,
    error text,
    read integer NOT NULL,
    skipped integer NOT NULL,
    too_short integer NOT NULL,
    duplicates integer NOT NULL,
    added integer NOT NULL,
    first_played_at timestamp with time zone,
    last_played_at timestamp with time zone,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    finished_at timestamp with time zone
);


--
-- Name: imports_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

CREATE SEQUENCE public.imports_id_seq
    AS integer
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


--
-- Name: imports_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: -
--

ALTER SEQUENCE public.imports_id_seq OWNED BY public.imports.id;


--
-- Name: listens; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.listens (
    id integer NOT NULL,
    user_id integer NOT NULL,
    track_title text NOT NULL,
    artist text NOT NULL,
    album text,
    played_at timestamp with time zone NOT NULL,
    track_mbid character varying(36),
    artist_mbid character varying(36),
    album_mbid character varying(36),
    duration_sec integer,
    artist_raw text NOT NULL,
    source character varying(16) DEFAULT 'lastfm'::character varying NOT NULL,
    import_id integer,
    loved boolean DEFAULT false NOT NULL,
    track_title_raw text NOT NULL,
    album_raw text,
    scrobble_token_id integer
);


--
-- Name: listens_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

CREATE SEQUENCE public.listens_id_seq
    AS integer
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


--
-- Name: listens_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: -
--

ALTER SEQUENCE public.listens_id_seq OWNED BY public.listens.id;


--
-- Name: now_playing; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.now_playing (
    user_id integer NOT NULL,
    artist text NOT NULL,
    track text NOT NULL,
    album text,
    started_at timestamp with time zone NOT NULL,
    expires_at timestamp with time zone NOT NULL
);


--
-- Name: scrobble_tokens; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.scrobble_tokens (
    id integer NOT NULL,
    user_id integer NOT NULL,
    label text,
    token_hash character varying(64) NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    last_used_at timestamp with time zone
);


--
-- Name: scrobble_tokens_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

CREATE SEQUENCE public.scrobble_tokens_id_seq
    AS integer
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


--
-- Name: scrobble_tokens_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: -
--

ALTER SEQUENCE public.scrobble_tokens_id_seq OWNED BY public.scrobble_tokens.id;


--
-- Name: shares; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.shares (
    id integer NOT NULL,
    share_token character varying(43) NOT NULL,
    user_id integer NOT NULL,
    range_from timestamp with time zone,
    range_to timestamp with time zone,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    revoked_at timestamp with time zone,
    label text,
    range_key character varying(16),
    include_now_playing boolean DEFAULT false NOT NULL
);


--
-- Name: shares_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

CREATE SEQUENCE public.shares_id_seq
    AS integer
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


--
-- Name: shares_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: -
--

ALTER SEQUENCE public.shares_id_seq OWNED BY public.shares.id;


--
-- Name: track_durations; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.track_durations (
    id integer NOT NULL,
    artist text NOT NULL,
    track_title text NOT NULL,
    duration_sec integer,
    fetched_at timestamp with time zone DEFAULT now() NOT NULL,
    sources_asked text[] DEFAULT '{}'::text[] NOT NULL
);


--
-- Name: track_durations_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

CREATE SEQUENCE public.track_durations_id_seq
    AS integer
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


--
-- Name: track_durations_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: -
--

ALTER SEQUENCE public.track_durations_id_seq OWNED BY public.track_durations.id;


--
-- Name: track_merges; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.track_merges (
    id integer NOT NULL,
    user_id integer NOT NULL,
    artist text NOT NULL,
    variant text NOT NULL,
    canonical text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL
);


--
-- Name: track_merges_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

CREATE SEQUENCE public.track_merges_id_seq
    AS integer
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


--
-- Name: track_merges_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: -
--

ALTER SEQUENCE public.track_merges_id_seq OWNED BY public.track_merges.id;


--
-- Name: users; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.users (
    id integer NOT NULL,
    username character varying(255) NOT NULL,
    is_admin boolean DEFAULT false NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    timezone character varying(64),
    discord_webhook_url text,
    weekly_report_week date,
    tidal_user_id character varying(64)
);


--
-- Name: users_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

CREATE SEQUENCE public.users_id_seq
    AS integer
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


--
-- Name: users_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: -
--

ALTER SEQUENCE public.users_id_seq OWNED BY public.users.id;


--
-- Name: album_art id; Type: DEFAULT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.album_art ALTER COLUMN id SET DEFAULT nextval('public.album_art_id_seq'::regclass);


--
-- Name: album_merges id; Type: DEFAULT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.album_merges ALTER COLUMN id SET DEFAULT nextval('public.album_merges_id_seq'::regclass);


--
-- Name: album_years id; Type: DEFAULT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.album_years ALTER COLUMN id SET DEFAULT nextval('public.album_years_id_seq'::regclass);


--
-- Name: allowlist_entries id; Type: DEFAULT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.allowlist_entries ALTER COLUMN id SET DEFAULT nextval('public.allowlist_entries_id_seq'::regclass);


--
-- Name: artist_merges id; Type: DEFAULT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.artist_merges ALTER COLUMN id SET DEFAULT nextval('public.artist_merges_id_seq'::regclass);


--
-- Name: artist_tags id; Type: DEFAULT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.artist_tags ALTER COLUMN id SET DEFAULT nextval('public.artist_tags_id_seq'::regclass);


--
-- Name: compare_invites id; Type: DEFAULT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.compare_invites ALTER COLUMN id SET DEFAULT nextval('public.compare_invites_id_seq'::regclass);


--
-- Name: compare_pairs id; Type: DEFAULT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.compare_pairs ALTER COLUMN id SET DEFAULT nextval('public.compare_pairs_id_seq'::regclass);


--
-- Name: imports id; Type: DEFAULT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.imports ALTER COLUMN id SET DEFAULT nextval('public.imports_id_seq'::regclass);


--
-- Name: listens id; Type: DEFAULT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.listens ALTER COLUMN id SET DEFAULT nextval('public.listens_id_seq'::regclass);


--
-- Name: scrobble_tokens id; Type: DEFAULT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.scrobble_tokens ALTER COLUMN id SET DEFAULT nextval('public.scrobble_tokens_id_seq'::regclass);


--
-- Name: shares id; Type: DEFAULT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.shares ALTER COLUMN id SET DEFAULT nextval('public.shares_id_seq'::regclass);


--
-- Name: track_durations id; Type: DEFAULT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.track_durations ALTER COLUMN id SET DEFAULT nextval('public.track_durations_id_seq'::regclass);


--
-- Name: track_merges id; Type: DEFAULT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.track_merges ALTER COLUMN id SET DEFAULT nextval('public.track_merges_id_seq'::regclass);


--
-- Name: users id; Type: DEFAULT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.users ALTER COLUMN id SET DEFAULT nextval('public.users_id_seq'::regclass);


--
-- Name: album_art album_art_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.album_art
    ADD CONSTRAINT album_art_pkey PRIMARY KEY (id);


--
-- Name: album_merges album_merges_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.album_merges
    ADD CONSTRAINT album_merges_pkey PRIMARY KEY (id);


--
-- Name: album_years album_years_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.album_years
    ADD CONSTRAINT album_years_pkey PRIMARY KEY (id);


--
-- Name: allowlist_entries allowlist_entries_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.allowlist_entries
    ADD CONSTRAINT allowlist_entries_pkey PRIMARY KEY (id);


--
-- Name: artist_merges artist_merges_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.artist_merges
    ADD CONSTRAINT artist_merges_pkey PRIMARY KEY (id);


--
-- Name: artist_tags artist_tags_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.artist_tags
    ADD CONSTRAINT artist_tags_pkey PRIMARY KEY (id);


--
-- Name: compare_invites compare_invites_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.compare_invites
    ADD CONSTRAINT compare_invites_pkey PRIMARY KEY (id);


--
-- Name: compare_invites compare_invites_token_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.compare_invites
    ADD CONSTRAINT compare_invites_token_key UNIQUE (token);


--
-- Name: compare_pairs compare_pairs_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.compare_pairs
    ADD CONSTRAINT compare_pairs_pkey PRIMARY KEY (id);


--
-- Name: imports imports_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.imports
    ADD CONSTRAINT imports_pkey PRIMARY KEY (id);


--
-- Name: listens listens_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.listens
    ADD CONSTRAINT listens_pkey PRIMARY KEY (id);


--
-- Name: now_playing now_playing_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.now_playing
    ADD CONSTRAINT now_playing_pkey PRIMARY KEY (user_id);


--
-- Name: scrobble_tokens scrobble_tokens_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.scrobble_tokens
    ADD CONSTRAINT scrobble_tokens_pkey PRIMARY KEY (id);


--
-- Name: shares shares_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.shares
    ADD CONSTRAINT shares_pkey PRIMARY KEY (id);


--
-- Name: shares shares_share_token_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.shares
    ADD CONSTRAINT shares_share_token_key UNIQUE (share_token);


--
-- Name: track_durations track_durations_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.track_durations
    ADD CONSTRAINT track_durations_pkey PRIMARY KEY (id);


--
-- Name: track_merges track_merges_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.track_merges
    ADD CONSTRAINT track_merges_pkey PRIMARY KEY (id);


--
-- Name: album_art uq_album_art; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.album_art
    ADD CONSTRAINT uq_album_art UNIQUE (artist, album);


--
-- Name: album_merges uq_album_merge_variant; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.album_merges
    ADD CONSTRAINT uq_album_merge_variant UNIQUE (user_id, artist, variant);


--
-- Name: album_years uq_album_year; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.album_years
    ADD CONSTRAINT uq_album_year UNIQUE (artist, album);


--
-- Name: artist_merges uq_artist_merge_variant; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.artist_merges
    ADD CONSTRAINT uq_artist_merge_variant UNIQUE (user_id, variant);


--
-- Name: artist_tags uq_artist_tags; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.artist_tags
    ADD CONSTRAINT uq_artist_tags UNIQUE (artist);


--
-- Name: compare_pairs uq_compare_pair; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.compare_pairs
    ADD CONSTRAINT uq_compare_pair UNIQUE (low_user_id, high_user_id);


--
-- Name: listens uq_listen_dedup; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.listens
    ADD CONSTRAINT uq_listen_dedup UNIQUE (user_id, artist_raw, track_title_raw, played_at);


--
-- Name: scrobble_tokens uq_scrobble_token_hash; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.scrobble_tokens
    ADD CONSTRAINT uq_scrobble_token_hash UNIQUE (token_hash);


--
-- Name: track_durations uq_track_duration; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.track_durations
    ADD CONSTRAINT uq_track_duration UNIQUE (artist, track_title);


--
-- Name: track_merges uq_track_merge_variant; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.track_merges
    ADD CONSTRAINT uq_track_merge_variant UNIQUE (user_id, artist, variant);


--
-- Name: users users_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.users
    ADD CONSTRAINT users_pkey PRIMARY KEY (id);


--
-- Name: users users_tidal_user_id_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.users
    ADD CONSTRAINT users_tidal_user_id_key UNIQUE (tidal_user_id);


--
-- Name: users users_username_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.users
    ADD CONSTRAINT users_username_key UNIQUE (username);


--
-- Name: ix_compare_invites_user_id; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX ix_compare_invites_user_id ON public.compare_invites USING btree (user_id);


--
-- Name: ix_compare_pairs_high_user_id; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX ix_compare_pairs_high_user_id ON public.compare_pairs USING btree (high_user_id);


--
-- Name: ix_imports_user_id; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX ix_imports_user_id ON public.imports USING btree (user_id);


--
-- Name: ix_listens_import_id; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX ix_listens_import_id ON public.listens USING btree (import_id);


--
-- Name: ix_listens_played_at; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX ix_listens_played_at ON public.listens USING btree (played_at);


--
-- Name: ix_listens_scrobble_token_id; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX ix_listens_scrobble_token_id ON public.listens USING btree (scrobble_token_id);


--
-- Name: ix_listens_user_artist_played; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX ix_listens_user_artist_played ON public.listens USING btree (user_id, artist, played_at);


--
-- Name: ix_listens_user_id; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX ix_listens_user_id ON public.listens USING btree (user_id);


--
-- Name: ix_scrobble_tokens_user_id; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX ix_scrobble_tokens_user_id ON public.scrobble_tokens USING btree (user_id);


--
-- Name: ix_shares_user_id; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX ix_shares_user_id ON public.shares USING btree (user_id);


--
-- Name: uq_allowlist_entry_email; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX uq_allowlist_entry_email ON public.allowlist_entries USING btree (lower((email)::text));


--
-- Name: uq_imports_one_active; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX uq_imports_one_active ON public.imports USING btree (user_id) WHERE (status IN ('pending', 'running'));


--
-- Name: uq_users_username_lower; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX uq_users_username_lower ON public.users USING btree (lower((username)::text));


--
-- Name: album_merges album_merges_user_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.album_merges
    ADD CONSTRAINT album_merges_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.users(id) ON DELETE CASCADE;


--
-- Name: artist_merges artist_merges_user_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.artist_merges
    ADD CONSTRAINT artist_merges_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.users(id) ON DELETE CASCADE;


--
-- Name: compare_invites compare_invites_user_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.compare_invites
    ADD CONSTRAINT compare_invites_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.users(id) ON DELETE CASCADE;


--
-- Name: compare_pairs compare_pairs_high_user_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.compare_pairs
    ADD CONSTRAINT compare_pairs_high_user_id_fkey FOREIGN KEY (high_user_id) REFERENCES public.users(id) ON DELETE CASCADE;


--
-- Name: compare_pairs compare_pairs_low_user_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.compare_pairs
    ADD CONSTRAINT compare_pairs_low_user_id_fkey FOREIGN KEY (low_user_id) REFERENCES public.users(id) ON DELETE CASCADE;


--
-- Name: imports imports_user_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.imports
    ADD CONSTRAINT imports_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.users(id) ON DELETE CASCADE;


--
-- Name: listens listens_import_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.listens
    ADD CONSTRAINT listens_import_id_fkey FOREIGN KEY (import_id) REFERENCES public.imports(id) ON DELETE CASCADE;


--
-- Name: listens listens_scrobble_token_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.listens
    ADD CONSTRAINT listens_scrobble_token_id_fkey FOREIGN KEY (scrobble_token_id) REFERENCES public.scrobble_tokens(id) ON DELETE SET NULL;


--
-- Name: listens listens_user_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.listens
    ADD CONSTRAINT listens_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.users(id) ON DELETE CASCADE;


--
-- Name: now_playing now_playing_user_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.now_playing
    ADD CONSTRAINT now_playing_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.users(id) ON DELETE CASCADE;


--
-- Name: scrobble_tokens scrobble_tokens_user_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.scrobble_tokens
    ADD CONSTRAINT scrobble_tokens_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.users(id) ON DELETE CASCADE;


--
-- Name: shares shares_user_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.shares
    ADD CONSTRAINT shares_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.users(id) ON DELETE CASCADE;


--
-- Name: track_merges track_merges_user_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.track_merges
    ADD CONSTRAINT track_merges_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.users(id) ON DELETE CASCADE;


--
-- PostgreSQL database dump complete
--


