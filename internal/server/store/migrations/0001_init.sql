-- The server connects as a role that owns nothing. Row-level security is enabled on every table that holds something
-- personal, so a query without a scope returns nothing instead of everything. The owner of the tables is not bound by
-- it: only migrations, backups and `nosquare db verify` run as the owner, and the server refuses to start as one.
--
-- Every transaction of the server sets app.actor_kind (anonymous, auth, system, account, grant), app.account_id and
-- app.grant_id. A grant is what a person has allowed an AI client: the ticked buildings, to read or to change. It is no
-- account: app_account() is null for it, so everything personal is out of its reach.

create function app_kind() returns text language sql stable
  return coalesce(nullif(current_setting('app.actor_kind', true), ''), 'anonymous');

create function app_account() returns uuid language sql stable
  return case when app_kind() = 'account' then nullif(current_setting('app.account_id', true), '')::uuid end;

-- The person behind an account or a grant.
create function app_person() returns uuid language sql stable
  return case when app_kind() in ('account', 'grant') then nullif(current_setting('app.account_id', true), '')::uuid end;

create function app_grant() returns uuid language sql stable
  return case when app_kind() = 'grant' then nullif(current_setting('app.grant_id', true), '')::uuid end;

create table accounts (
  id             uuid primary key,
  email          text not null unique check (email = lower(email)),
  name           text not null default '',
  company        text not null default '',
  locale         text not null default 'en',
  building_limit integer check (building_limit >= 0),
  is_admin       boolean not null default false,
  created_at     timestamptz not null default now(),
  disabled       boolean not null default false, -- by an administrator
  closed_at      timestamptz, -- by the person; erased 30 days later, disabled or not
  status         text not null generated always as
                 (case when disabled then 'disabled' when closed_at is not null then 'closed' else 'active' end) stored
);

create table access_requests (
  id         uuid primary key,
  email      text not null check (email = lower(email)),
  name       text not null,
  company    text not null default '',
  message    text not null default '',
  locale     text not null,
  status     text not null default 'pending' check (status in ('pending', 'approved', 'rejected')),
  created_at timestamptz not null default now(),
  decided_by uuid references accounts on delete set null,
  decided_at timestamptz
);
create unique index access_requests_pending on access_requests (email) where status = 'pending';

create table buildings (
  id              uuid primary key,
  name            text not null,
  head_version_id uuid,
  stored_bytes    bigint not null default 0,
  created_by      uuid references accounts on delete set null,
  created_at      timestamptz not null default now(),
  updated_at      timestamptz not null default now(),
  deleted_at      timestamptz
);

create table building_members (
  building_id uuid not null references buildings on delete cascade,
  account_id  uuid not null references accounts on delete cascade,
  role        text not null check (role in ('owner', 'editor', 'viewer')),
  added_by    uuid references accounts on delete set null,
  added_at    timestamptz not null default now(),
  primary key (building_id, account_id)
);
create index building_members_account on building_members (account_id);

create table invitations (
  id          uuid primary key,
  building_id uuid not null references buildings on delete cascade,
  email       text not null check (email = lower(email)),
  role        text not null check (role in ('owner', 'editor', 'viewer', 'hand_over')), -- see answer_invitation
  token_hash  bytea not null unique,
  invited_by  uuid not null references accounts on delete cascade,
  created_at  timestamptz not null default now(),
  expires_at  timestamptz not null,
  accepted_at timestamptz,
  revoked_at  timestamptz
);
-- one open invitation for an address, or a member who was removed could come back with another one
create unique index invitations_open on invitations (building_id, email) where accepted_at is null and revoked_at is null;
create index invitations_email on invitations (email);

create table login_tokens (
  id            uuid primary key,
  email         text not null,
  purpose       text not null check (purpose in ('mail', 'console')),
  token_hash    bytea not null unique,
  code_hash     bytea,
  browser_hash  bytea,
  next_path     text not null default '',
  created_at    timestamptz not null default now(),
  expires_at    timestamptz not null,
  used_at       timestamptz,
  attempts      integer not null default 0,
  check (purpose = 'console' or (code_hash is not null and browser_hash is not null))
);
create index login_tokens_browser on login_tokens (browser_hash);
create index login_tokens_email on login_tokens (email);

create table sessions (
  id           uuid primary key,
  account_id   uuid not null references accounts on delete cascade,
  token_hash   bytea not null unique,
  client_hint  text not null default '',
  created_at   timestamptz not null default now(),
  last_used_at timestamptz not null default now(),
  expires_at   timestamptz not null,
  revoked_at   timestamptz
);
create index sessions_account on sessions (account_id);

create table mail_outbox (
  id         uuid primary key,
  kind       text not null check (kind in ('sign_in', 'invitation', 'approval', 'closed')),
  recipient  text not null,
  subject    text not null,
  body       text not null, -- emptied when the mail is sent or dropped
  attempts   integer not null default 0,
  created_at timestamptz not null default now(),
  send_after timestamptz not null default now(),
  drop_after timestamptz not null,
  done_at    timestamptz,
  result     text not null default '' check (result in ('', 'sent', 'dropped', 'refused')),
  trace_id   text not null default ''
);
create index mail_outbox_open on mail_outbox (send_after) where done_at is null;

create table rate_events (
  bucket text not null, -- never holds a readable address
  at     timestamptz not null default now()
);
create index rate_events_bucket on rate_events (bucket, at);

create table blobs (
  building_id uuid not null references buildings on delete cascade,
  hash        bytea not null check (length(hash) = 32),
  raw_size    bigint not null,
  data        bytea not null, -- gzip
  primary key (building_id, hash)
);
alter table blobs alter column data set storage external;

create table versions (
  id           uuid primary key,
  building_id  uuid not null references buildings on delete cascade,
  seq          integer not null,
  parent_id    uuid,
  manifest     jsonb not null,
  input_hash   text not null,
  core_version text not null,
  summary      jsonb not null,
  message      text not null default '',
  created_by   uuid references accounts on delete set null,
  via          text not null check (via in ('web', 'api', 'mcp')),
  client       text not null default '', -- name of the AI client
  pinned       boolean not null default false,
  created_at   timestamptz not null default now(),
  unique (building_id, seq),
  unique (building_id, id)
);
alter table buildings add constraint buildings_head foreign key (id, head_version_id)
  references versions (building_id, id) deferrable initially deferred;

-- Results of the core. They are derived from the blobs of a version and can be computed again at any time.
create table geometries (
  building_id  uuid not null references buildings on delete cascade,
  input_hash   text not null,
  core_version text not null,
  hash         bytea not null check (length(hash) = 32),
  raw_size     bigint not null,
  data         bytea not null, -- gzip
  report       bytea not null, -- gzip
  preview      text not null default '',
  created_at   timestamptz not null default now(),
  primary key (building_id, input_hash, core_version)
);
alter table geometries alter column data set storage external;
alter table geometries alter column report set storage external;

create table idempotency_keys (
  account_id   uuid not null references accounts on delete cascade,
  key          text not null,
  request_hash bytea not null,
  status       integer not null default 0, -- 0 while the first request is running
  headers      jsonb not null default '{}',
  response     bytea not null default '',
  created_at   timestamptz not null default now(),
  primary key (account_id, key)
);

-- AI clients that have registered themselves; those that publish a document about themselves need no row.
create table oauth_clients (
  id            text primary key,
  name          text not null,
  redirect_uris text[] not null,
  created_at    timestamptz not null default now()
);

-- What a person has allowed a client. It begins with a code that the client exchanges for tokens, once.
create table grants (
  id              uuid primary key,
  account_id      uuid not null references accounts on delete cascade,
  client_id       text not null,
  client_name     text not null,
  redirect_uri    text not null,
  resource        text not null, -- address of the MCP endpoint the tokens are for
  may_write       boolean not null,
  code_hash       bytea not null unique,
  code_challenge  text not null,
  code_expires_at timestamptz not null,
  created_at      timestamptz not null default now(),
  activated_at    timestamptz, -- when the code was exchanged
  last_used_at    timestamptz,
  revoked_at      timestamptz
);
create index grants_account on grants (account_id);

create table grant_buildings (
  grant_id    uuid not null references grants on delete cascade,
  building_id uuid not null references buildings on delete cascade,
  primary key (grant_id, building_id)
);
create index grant_buildings_building on grant_buildings (building_id);

create table grant_tokens (
  token_hash bytea primary key,
  grant_id   uuid not null references grants on delete cascade,
  kind       text not null check (kind in ('access', 'refresh')),
  created_at timestamptz not null default now(),
  expires_at timestamptz not null,
  used_at    timestamptz -- a refresh token works once; a second time means that somebody has a copy
);
create index grant_tokens_grant on grant_tokens (grant_id);

-- The second step of a change: the token from its preview, bound to exactly this change.
create table confirmations (
  token_hash   bytea primary key,
  grant_id     uuid not null references grants on delete cascade,
  request_hash bytea not null,
  expires_at   timestamptz not null
);
create index confirmations_grant on confirmations (grant_id);

create table audit_log (
  id          uuid primary key,
  at          timestamptz not null default now(),
  actor_kind  text not null,
  actor_id    uuid,
  building_id uuid,
  action      text not null,
  target      text not null default '',
  trace_id    text not null default '',
  network     text not null default '',
  details     jsonb not null default '{}'
);
create index audit_log_building on audit_log (building_id, at desc);
create index audit_log_actor on audit_log (actor_id, at desc);

-- Who may see what ----------------------------------------------------------------------------------------------------
-- These functions run as the owner, because a policy on building_members cannot ask building_members itself.

-- The role of the current account in a building; a deleted building exists for its owners only. A grant reaches the
-- buildings ticked for it and is never more than an editor there, nor more than the person is at this moment.
create function app_role(building uuid) returns text language sql stable security definer set search_path = public, pg_temp
  return (select case when app_kind() = 'account' then m.role
                      when g.may_write and m.role in ('owner', 'editor') then 'editor' else 'viewer' end
          from building_members m join buildings b on b.id = m.building_id
          left join grant_buildings ticked on ticked.grant_id = app_grant() and ticked.building_id = m.building_id
          left join grants g on g.id = ticked.grant_id and g.account_id = m.account_id and g.revoked_at is null
          where m.building_id = building and m.account_id = app_person()
            and (app_kind() = 'account' or g.id is not null)
            and (b.deleted_at is null or (m.role = 'owner' and app_kind() = 'account')));

create function app_is_admin() returns boolean language sql stable security definer set search_path = public, pg_temp
  return exists (select from accounts where id = app_account() and is_admin and status = 'active');

create function app_shares_building(other uuid) returns boolean language sql stable security definer
  set search_path = public, pg_temp
  return exists (select from building_members mine join building_members theirs using (building_id)
                 where mine.account_id = app_account() and theirs.account_id = other);

alter table accounts enable row level security;
create policy read on accounts for select
  using (app_kind() in ('auth', 'system') or id = app_person() or app_shares_building(id) or app_is_admin());
create policy sign_up on accounts for insert with check (app_kind() = 'auth' or app_is_admin());
create policy change on accounts for update using (id = app_account());

alter table access_requests enable row level security;
create policy ask on access_requests for insert with check (app_kind() = 'anonymous' and status = 'pending');
create policy read on access_requests for select using (app_is_admin());
create policy own on access_requests for select using (email = (select a.email from accounts a where a.id = app_account()));
create policy decide on access_requests for update using (app_is_admin());
create policy sweep_read on access_requests for select using (app_kind() = 'system');
create policy sweep on access_requests for delete using (app_kind() = 'system');

alter table login_tokens enable row level security;
create policy auth_only on login_tokens using (app_kind() in ('auth', 'system'));

alter table sessions enable row level security;
create policy read on sessions using (app_kind() in ('auth', 'system') or account_id = app_account());

alter table mail_outbox enable row level security;
create policy queue on mail_outbox for insert with check (true);
create policy send on mail_outbox using (app_kind() = 'system');

alter table idempotency_keys enable row level security;
create policy own on idempotency_keys using (account_id = app_account());
create policy sweep on idempotency_keys using (app_kind() = 'system');

alter table buildings enable row level security;
create policy read on buildings for select using (app_role(id) is not null);
create policy change on buildings for update using (app_role(id) in ('owner', 'editor'))
  with check (app_role(id) = 'owner' or (app_role(id) = 'editor' and deleted_at is null));

alter table building_members enable row level security;
create policy read on building_members for select using (app_role(building_id) is not null);
-- nobody is made an owner without being asked: that takes an invitation, see answer_invitation
create policy change on building_members for update using (app_role(building_id) = 'owner') with check (role <> 'owner');
create policy remove on building_members for delete
  using (app_role(building_id) = 'owner' or account_id = app_account());

-- Editors may invite viewers, owners anybody.
alter table invitations enable row level security;
create policy read on invitations for select
  using ((app_role(building_id) in ('owner', 'editor') and app_kind() = 'account') or app_kind() = 'system');
create policy invite on invitations for insert with check (invited_by = app_account()
  and (app_role(building_id) = 'owner' or (app_role(building_id) = 'editor' and role = 'viewer')));
create policy revoke on invitations for update using (app_role(building_id) = 'owner' or invited_by = app_account())
  with check (revoked_at is not null);
create policy sweep on invitations for delete using (app_kind() = 'system');

alter table blobs enable row level security;
create policy read on blobs for select using (app_role(building_id) is not null);
create policy write on blobs for insert with check (app_role(building_id) in ('owner', 'editor'));
create policy remove on blobs for delete using (app_role(building_id) in ('owner', 'editor'));

alter table versions enable row level security;
create policy read on versions for select using (app_role(building_id) is not null);
create policy write on versions for insert
  with check (app_role(building_id) in ('owner', 'editor') and created_by = app_person());
create policy pin on versions for update using (app_role(building_id) in ('owner', 'editor'));
-- an AI client makes room only among the versions that came from one, never by pushing out what a person has made
create policy remove on versions for delete
  using (app_role(building_id) in ('owner', 'editor') and (via = 'mcp' or app_kind() = 'account'));

-- A result is computed by the server when any member looks at a version, so every member may cause it to be stored.
alter table geometries enable row level security;
create policy read on geometries for select using (app_role(building_id) is not null);
create policy write on geometries for insert with check (app_role(building_id) is not null);
create policy remove on geometries for delete using (app_role(building_id) in ('owner', 'editor'));

-- A person gives and takes grants for their own buildings; the token endpoint (auth) turns codes into tokens.
alter table oauth_clients enable row level security;
create policy register on oauth_clients for insert with check (app_kind() = 'anonymous');
create policy read on oauth_clients for select using (app_kind() in ('account', 'system'));
create policy sweep on oauth_clients for delete using (app_kind() = 'system');

alter table grants enable row level security;
create policy own on grants using (account_id = app_account());
create policy tokens on grants using (app_kind() in ('auth', 'system'));

alter table grant_buildings enable row level security;
create policy own on grant_buildings for select using (exists (select from grants g where g.id = grant_id and g.account_id = app_account()));
create policy itself on grant_buildings for select using (grant_id = app_grant());
create policy tick on grant_buildings for insert
  with check (app_role(building_id) is not null and exists (select from grants g where g.id = grant_id and g.account_id = app_account()));
create policy untick on grant_buildings for delete using (exists (select from grants g where g.id = grant_id and g.account_id = app_account()));

alter table grant_tokens enable row level security;
create policy auth_only on grant_tokens using (app_kind() in ('auth', 'system'));

alter table confirmations enable row level security;
create policy own on confirmations using (grant_id = app_grant());
create policy sweep on confirmations using (app_kind() = 'system');

alter table audit_log enable row level security;
create policy write on audit_log for insert with check (
  (building_id is null and app_kind() in ('auth', 'system'))
  or (actor_id is not distinct from app_person() and (building_id is null or app_role(building_id) is not null)));
create policy read on audit_log for select using (
  app_role(building_id) = 'owner' or actor_id = app_account() or (building_id is null and app_is_admin()));

-- Steps that need more than the rights of the current account ------------------------------------------------------------
-- Each one checks what it needs itself.

-- Whether an account owns as many buildings as it may.
create function has_enough(who accounts, default_limit integer) returns boolean language sql stable security definer
  set search_path = public, pg_temp
  return (select count(*) from building_members m join buildings b on b.id = m.building_id
          where m.account_id = who.id and m.role = 'owner' and b.deleted_at is null) >= coalesce(who.building_limit, default_limit);

-- The same for the current account, to refuse a building before anything is computed for it.
create function may_own_more(default_limit integer) returns boolean language sql stable security definer
  set search_path = public, pg_temp
  return exists (select from accounts a where a.id = app_account() and a.status = 'active' and not has_enough(a, default_limit));

-- Creates a building with the current account as its owner, unless the account has reached its limit.
create function create_building(new_id uuid, new_name text, default_limit integer) returns boolean
  language plpgsql security definer set search_path = public, pg_temp as $$
declare
  me accounts;
begin
  select * into me from accounts where id = app_account() and status = 'active' for update;
  if not found then
    raise exception 'no active account' using errcode = '42501';
  end if;
  if has_enough(me, default_limit) then
    return false;
  end if;
  insert into buildings (id, name, created_by) values (new_id, new_name, me.id);
  insert into building_members (building_id, account_id, role, added_by) values (new_id, me.id, 'owner', me.id);
  return true;
end $$;

-- Takes a deletion back; null when there is nothing to restore, false when the account has reached its limit.
create function restore_building(target uuid, default_limit integer) returns boolean
  language plpgsql security definer set search_path = public, pg_temp as $$
declare
  me accounts;
begin
  select * into me from accounts where id = app_account() and status = 'active' for update;
  if not found or not exists (select from buildings b join building_members m on m.building_id = b.id
      where b.id = target and m.account_id = me.id and m.role = 'owner' and b.deleted_at > now() - interval '30 days') then
    return null;
  end if;
  if has_enough(me, default_limit) then
    return false;
  end if;
  update buildings set deleted_at = null, updated_at = now() where id = target;
  return true;
end $$;

-- Whether an owner of a building has more stored than all buildings of the limit together may take up. Deleted buildings
-- count until they are erased, so that creating and deleting in turn gains nothing.
create function owner_is_full(target uuid, default_limit integer, bytes_per_building bigint) returns boolean
  language plpgsql security definer set search_path = public, pg_temp as $$
begin
  if app_role(target) is null then
    raise exception 'not a member' using errcode = '42501';
  end if;
  perform from accounts where id in (select account_id from building_members where building_id = target and role = 'owner')
    order by id for update;
  return exists (select from building_members o join accounts a on a.id = o.account_id
    where o.building_id = target and o.role = 'owner' and coalesce(a.building_limit, default_limit) * bytes_per_building <
      (select sum(b.stored_bytes) from building_members m join buildings b on b.id = m.building_id
       where m.account_id = a.id and m.role = 'owner'));
end $$;

-- Erases what was deleted 30 days ago, and the log after 12 months. Files, versions and members go with their building.
create function erase_old() returns void language plpgsql security definer set search_path = public, pg_temp as $$
begin
  if coalesce(app_kind(), '') <> 'system' then
    raise exception 'only the server itself' using errcode = '42501';
  end if;
  delete from buildings where deleted_at < now() - interval '30 days';
  delete from access_requests where email in (select email from accounts where closed_at < now() - interval '30 days');
  delete from invitations where email in (select email from accounts where closed_at < now() - interval '30 days');
  delete from accounts where closed_at < now() - interval '30 days';
  delete from audit_log where at < now() - interval '12 months';
end $$;

-- An invitation counts while it is unanswered and in time, and while the person who sent it could still send it.
create function is_open(i invitations) returns boolean language sql stable security definer set search_path = public, pg_temp
  return i.accepted_at is null and i.revoked_at is null and i.expires_at > now()
    and exists (select from buildings b join building_members m on m.building_id = b.id join accounts a on a.id = m.account_id
                where b.id = i.building_id and b.deleted_at is null and a.id = i.invited_by and a.status = 'active'
                  and (m.role = 'owner' or (m.role = 'editor' and i.role = 'viewer')));

-- What the holder of an invitation link may know before signing in.
create function invitation_by_token(token bytea)
  returns table (id uuid, building_id uuid, building_name text, email text, role text, inviter text)
  language sql stable security definer set search_path = public, pg_temp as $$
  select i.id, i.building_id, b.name, i.email, i.role, coalesce(nullif(a.name, ''), a.email)
  from invitations i join buildings b on b.id = i.building_id join accounts a on a.id = i.invited_by
  where i.token_hash = token and is_open(i)
$$;

-- Open invitations to the confirmed address of the current account.
create function my_invitations()
  returns table (id uuid, building_id uuid, building_name text, email text, role text, inviter text)
  language sql stable security definer set search_path = public, pg_temp as $$
  select i.id, i.building_id, b.name, i.email, i.role, coalesce(nullif(a.name, ''), a.email)
  from invitations i join buildings b on b.id = i.building_id join accounts a on a.id = i.invited_by
  join accounts me on me.id = app_account() and me.email = i.email
  where is_open(i)
  order by i.created_at
$$;

-- Makes room for a new invitation to an address: an owner replaces any other one, an editor only their own and those
-- that are no longer good. False when an open one of somebody else stays.
create function replace_invitation(target uuid, address text) returns boolean
  language plpgsql security definer set search_path = public, pg_temp as $$
begin
  if coalesce(app_role(target), '') not in ('owner', 'editor') then
    raise exception 'not allowed to invite' using errcode = '42501';
  end if;
  update invitations i set revoked_at = now()
    where i.building_id = target and i.email = address and i.accepted_at is null and i.revoked_at is null
      and (app_role(target) = 'owner' or i.invited_by = app_account() or not is_open(i));
  return not exists (select from invitations i
    where i.building_id = target and i.email = address and i.accepted_at is null and i.revoked_at is null);
end $$;

-- Accepts or declines one of them; returns the building, or null when there is nothing to accept. An owner is a member
-- who has accepted an invitation for that; the building then counts for the limit of that person. With hand_over the
-- invited address need not be a member yet, and whoever hands over stays as an editor.
create function answer_invitation(invitation uuid, accept boolean, default_limit integer) returns uuid
  language plpgsql security definer set search_path = public, pg_temp as $$
declare
  target invitations;
  me accounts;
begin
  select * into me from accounts where id = app_account() and status = 'active' for update;
  select i.* into target from invitations i where i.id = invitation and i.email = me.email for update of i;
  if not found or not is_open(target) then
    return null;
  end if;
  if not accept then
    update invitations set revoked_at = now() where id = target.id;
    return target.building_id;
  end if;
  if target.role in ('owner', 'hand_over') then
    -- an administrator who hands a building over approves the account by that
    if target.role = 'hand_over' and me.building_limit = 0
        and exists (select from accounts where id = target.invited_by and is_admin and status = 'active') then
      update accounts set building_limit = null where id = me.id returning * into me;
    end if;
    if has_enough(me, default_limit) then
      raise exception 'the account owns enough buildings' using errcode = '23514', constraint = 'building_limit';
    end if;
    update building_members set role = 'owner' where building_id = target.building_id and account_id = me.id;
    if not found then
      if target.role = 'owner' then
        return null;
      end if;
      insert into building_members (building_id, account_id, role, added_by) values (target.building_id, me.id, 'owner', target.invited_by);
    end if;
    if target.role = 'hand_over' then
      update building_members set role = 'editor' where building_id = target.building_id and account_id = target.invited_by;
    end if;
  else
    insert into building_members (building_id, account_id, role, added_by)
      values (target.building_id, me.id, target.role, target.invited_by)
      on conflict (building_id, account_id) do nothing;
  end if;
  update invitations set accepted_at = now() where id = target.id;
  return target.building_id;
end $$;

-- Whoever leaves or is removed takes no invitation along with which they could come back, and their AI clients forget
-- the building.
create function forget_invitations() returns trigger language plpgsql security definer set search_path = public, pg_temp as $$
begin
  update invitations i set revoked_at = now() from accounts a
    where a.id = old.account_id and i.email = a.email and i.building_id = old.building_id
      and i.accepted_at is null and i.revoked_at is null;
  delete from grant_buildings t using grants g
    where g.id = t.grant_id and g.account_id = old.account_id and t.building_id = old.building_id;
  return null;
end $$;
create trigger removed_member_has_no_invitation after delete on building_members
  for each row execute function forget_invitations();

-- Whether an address may sign in although it has no account yet.
create function is_invited(address text) returns boolean language sql stable security definer
  set search_path = public, pg_temp
  return exists (select from invitations i where i.email = address and is_open(i));

-- The configuration decides who administers the instance; nothing else can set the flag.
create function sync_admins(addresses text[]) returns void language plpgsql security definer
  set search_path = public, pg_temp as $$
begin
  if coalesce(app_kind(), '') not in ('auth', 'system') then
    raise exception 'only the server itself' using errcode = '42501';
  end if;
  update accounts set is_admin = (email = any (addresses)) where is_admin is distinct from (email = any (addresses));
end $$;

-- An administrator changes the limit or the status of an account; disabling ends all sessions and grants.
create function administer_account(target uuid, new_status text, new_limit integer) returns boolean
  language plpgsql security definer set search_path = public, pg_temp as $$
begin
  if not app_is_admin() or (target = app_account() and new_status = 'disabled') then
    return false;
  end if;
  -- whether its owner has closed it is something else and stays as it is: it is erased in time, and enabling does not reopen it
  update accounts set disabled = (new_status = 'disabled'), building_limit = new_limit where id = target;
  if not found then
    return false;
  end if;
  if new_status = 'disabled' then
    update sessions set revoked_at = now() where account_id = target and revoked_at is null;
    update grants set revoked_at = now() where account_id = target and revoked_at is null;
  end if;
  return true;
end $$;

-- Closes the current account: what nobody else owns is deleted with it, everything else is left. Both can be taken back
-- for 30 days, the first one by the person who signs in again.
create function close_account() returns boolean language plpgsql security definer set search_path = public, pg_temp as $$
declare
  me uuid;
begin
  select id into me from accounts where id = app_account() and status = 'active' for update;
  if not found then
    return false;
  end if;
  perform from buildings where id in (select building_id from building_members where account_id = me) order by id for update;
  update buildings b set deleted_at = now() where b.deleted_at is null
    and exists (select from building_members m where m.building_id = b.id and m.account_id = me and m.role = 'owner')
    and not exists (select from building_members m where m.building_id = b.id and m.account_id <> me and m.role = 'owner');
  delete from building_members mine where mine.account_id = me
    and exists (select from building_members m where m.building_id = mine.building_id and m.account_id <> me and m.role = 'owner');
  update invitations set revoked_at = now() where invited_by = me and accepted_at is null and revoked_at is null;
  update sessions set revoked_at = now() where account_id = me and revoked_at is null;
  update grants set revoked_at = now() where account_id = me and revoked_at is null;
  update accounts set closed_at = now() where id = me;
  return true;
end $$;

-- Whoever proves the address again within the 30 days gets the account back, unless an administrator has disabled it.
create function reopen_account(address text) returns boolean language plpgsql security definer set search_path = public, pg_temp as $$
begin
  if coalesce(app_kind(), '') <> 'auth' then
    raise exception 'only the server itself' using errcode = '42501';
  end if;
  update accounts set closed_at = null where email = address and status = 'closed';
  return found;
end $$;

create function instance_counts() returns table (accounts bigint, buildings bigint, stored_bytes bigint)
  language sql stable security definer set search_path = public, pg_temp as $$
  select (select count(*) from accounts), (select count(*) from buildings where deleted_at is null),
         (select coalesce(sum(stored_bytes), 0)::bigint from buildings)
$$;

-- A building always keeps an owner. The lock makes two owners who remove each other wait for one another.
create function keep_an_owner() returns trigger language plpgsql security definer set search_path = public, pg_temp as $$
begin
  perform from buildings where id = old.building_id for update;
  if found and not exists (select from building_members where building_id = old.building_id and role = 'owner') then
    raise exception 'a building needs an owner' using errcode = '23514', constraint = 'building_keeps_an_owner';
  end if;
  return null;
end $$;
create trigger building_keeps_an_owner after update or delete on building_members
  for each row when (old.role = 'owner') execute function keep_an_owner();

revoke execute on all functions in schema public from public;
