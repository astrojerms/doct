" Bind the arguments to the inspection, never to the current file or cursor.
function! doct#draft#open(ctx) abort
  let thread = a:ctx.thread
  if empty(trim(thread.id)) || thread.id =~# '^-'
    throw 'This thread ID cannot be passed to doct reply'
  endif
  let args = ['reply', a:ctx.path, thread.id, '--revision', a:ctx.revision,
        \ '--guard', thread.controls[0].guard, '--body-stdin', '--json']
  let author = get(g:, 'doct_author', '')
  if exists('g:doct_author')
    if type(author) != v:t_string || empty(trim(author))
      throw 'g:doct_author must be a nonblank display name'
    endif
    call add(args, '--author=' . author)
  endif

  " No filename, filetype hooks, recovery files or global option changes.
  noautocmd keepalt botright new
  noautocmd setlocal buftype=nofile bufhidden=wipe nobuflisted noswapfile noundofile
  noautocmd setlocal nomodeline modifiable noreadonly foldmethod=manual nofoldenable
  noautocmd setlocal noautoindent nosmartindent nocindent noexpandtab softtabstop=0
  noautocmd setlocal formatoptions= textwidth=0 wrapmargin=0 noscrollbind nocursorbind
  let b:doct_draft = {'ctx': a:ctx, 'args': args, 'author': author, 'sending': 0, 'sent': 0}
  echo 'doct: Write a reply, then Esc and :DoctSend or :DoctCancel'
  startinsert
endfunction

function! s:current() abort
  if !exists('b:doct_draft') || &buftype !=# 'nofile' || !empty(bufname('%'))
    throw 'Use this command in a :DoctReply draft'
  endif
  if b:doct_draft.sending
    throw 'Reply already in progress'
  endif
  return b:doct_draft
endfunction

function! doct#draft#cancel() abort
  call s:current()
  noautocmd keepalt bwipeout!
  echomsg 'doct: Draft discarded'
endfunction

function! s:body() abort
  let lines = getline(1, '$')
  " A newline inside a single Vim line represents NUL, not a line break.
  if match(lines, "\n") >= 0
    throw 'Remove NUL bytes from the draft before sending'
  endif
  if match(lines, '[^[:space:]]') < 0
    throw 'Write a nonblank reply before sending'
  endif
  return join(lines, "\n")
endfunction

function! s:confirmed(draft, result, body) abort
  let ctx = a:draft.ctx
  let t = a:result.thread
  if a:result.path isnot# ctx.path || a:result.document_id isnot# ctx.document_id
        \ || a:result.revision isnot# ctx.revision || t.id isnot# ctx.thread.id
        \ || t.status !=# 'open' || t.controls[0].guard ==# ctx.thread.controls[0].guard
        \ || t.anchor !=# ctx.thread.anchor || get(t, 'target', {}) !=# get(ctx.thread, 'target', {})
        \ || len(t.messages) != len(get(ctx.thread, 'messages', [])) + 1
    return 0
  endif
  let last = t.messages[-1]
  return !empty(last.id) && !empty(last.author) && last.body is# a:body
        \ && (empty(a:draft.author) || last.author is# a:draft.author)
endfunction

function! doct#draft#send() abort
  let draft = s:current()
  if draft.sent
    throw 'Reply already sent; inspect the discussion before composing again'
  endif
  call doct#check_view(draft.ctx)
  call doct#bridge#check(draft.ctx)
  let body = s:body()
  let tick = b:changedtick
  let draft.sending = 1
  try
    let result = doct#bridge#run(draft.ctx, draft.args, body)
    let draft.sent = s:confirmed(draft, result, body)
  catch
    " The process may have committed before losing its response.
    let draft.sent = 0
  finally
    let draft.sending = 0
  endtry
  if !draft.sent
    throw 'Reply not confirmed. Draft kept; inspect :DoctThreads from the source before retrying'
  endif

  " Job callbacks can change focus or edit a buffer while the CLI runs.
  if get(b:, 'doct_draft', {}) isnot draft || b:changedtick != tick
    throw 'Reply sent. Draft changed or lost focus; inspect :DoctThreads from the source'
  endif
  try
    noautocmd keepalt bwipeout!
    call doct#sent(draft.ctx, result.thread)
  catch
    throw 'Reply sent but could not refresh the view; inspect :DoctThreads from the source'
  endtry
  echomsg 'doct: Reply sent'
endfunction
