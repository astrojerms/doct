" A view owns one inspection. Never parse IDs or offsets back out of its text.
function! s:text(value) abort
  return substitute(a:value, '[\x01-\x1f\x7f-\x9f\u061c\u200e\u200f\u2028-\u202e\u2066-\u2069]',
        \ '\=printf("<%04X>", char2nr(submatch(0)))', 'g')
endfunction

function! s:quoted(value) abort
  return s:text(json_encode(a:value))
endfunction

function! s:author(name, agent) abort
  return (a:agent ? 'agent ' : '') . s:quoted(a:name)
endfunction

function! s:thread_author(thread) abort
  " A highlight's first reply is not its opener, even under the same name.
  let first = get(a:thread.messages, 0, {})
  let agent = get(first, 'agent', 0) && first.author ==# a:thread.author
        \ && first.created_at ==# a:thread.created_at && !has_key(first, 'response')
  return s:author(a:thread.author, agent)
endfunction

function! s:placement(thread) abort
  let loc = a:thread.location
  if loc.state !=# 'attached'
    return loc.state . (has_key(loc, 'reason') ? ': ' . s:text(loc.reason) : '')
  endif
  let moved = loc.start != a:thread.anchor.start
  return printf('attached at bytes [%d, %d)', loc.start, loc.end)
        \ . (moved ? ' (moved from byte ' . a:thread.anchor.start . ')' : '')
endfunction

function! s:target(target) abort
  let t = a:target
  let label = t.kind . ' ' . t.artifact.kind . ' ' . t.artifact.key
  if has_key(t, 'element')
    let label .= ' / ' . t.element
  elseif has_key(t, 'rect')
    let r = t.rect
    let label .= printf(' / %s x=%d y=%d width=%d height=%d',
          \ t.image.path, r.x, r.y, r.width, r.height)
  endif
  return s:text(label)
endfunction

function! s:reviewed(lines, selection) abort
  let sel = a:selection
  call add(a:lines, 'Reviewed revision: ' . s:text(sel.revision))
  call add(a:lines, printf('Reviewed bytes [%d, %d): %s',
        \ sel.start, sel.start + strlen(sel.quote), s:text(sel.quote)))
endfunction

" The CLI checks the submitted question and projects its original range and
" freshness. Neither the current anchor nor an edited body supplies a choice.
function! s:answer(lines, answer, selection) abort
  let sel = a:selection
  let value = s:quoted(a:answer.value)
  if a:answer.kind ==# 'approve'
    let value .= a:answer.value ? ' (approved)' : ' (rejected)'
  endif
  call add(a:lines, printf('Design answer (%s): %s = %s',
        \ sel.stale ? 'stale' : 'current', s:text(a:answer.kind), value))
  call add(a:lines, 'Question: ' . s:quoted(a:answer.question_id))
  call add(a:lines, 'Question digest: ' . s:text(a:answer.digest))
  call add(a:lines, 'Reviewed revision: ' . s:text(sel.revision))
  call add(a:lines, printf('Reviewed bytes [%d, %d)', sel.start, sel.end))
  call add(a:lines, 'Explanation:')
endfunction

" Match doct summary against this inspection, not a second read or the old anchor start.
function! s:request_states(thread, revision) abort
  let states = {}
  let loc = a:thread.location
  for msg in a:thread.messages
    if has_key(msg, 'request')
      let q = msg.request
      let current = q.revision ==# a:revision && loc.state ==# 'attached'
            \ && loc.start == q.start && loc.end == q.start + strlen(q.quote)
            \ && q.quote ==# a:thread.anchor.quote
      let states[msg.id] = current ? 'outstanding' : 'stale'
    elseif has_key(msg, 'response') && states[msg.response.request_id] ==# 'outstanding'
      let states[msg.response.request_id] = 'current'
    endif
  endfor
  return states
endfunction

function! s:detail(thread, revision) abort
  let t = a:thread
  let lines = ['Thread: ' . s:text(t.id) . '  ' . t.status . '  by ' . s:thread_author(t)
        \ . (get(t, 'unhighlighted', 0) ? '  (unhighlighted)' : '')]
  if has_key(t, 'target')
    call add(lines, 'Stored target: ' . s:target(t.target))
    if has_key(t.target, 'image')
      call add(lines, 'Original image SHA-256: ' . s:text(t.target.image.sha256))
    endif
    call s:reviewed(lines, t.anchor)
  else
    call add(lines, 'Original: ' . s:text(t.original_quote))
  endif
  call add(lines, 'Placement: ' . s:placement(t))
  if has_key(t, 'current_quote')
    call add(lines, 'Current preview: ' . s:text(t.current_quote))
  elseif t.anchor.quote !=# t.original_quote
    call add(lines, (t.location.state ==# 'attached' ? 'Current: ' : 'Anchor: ') . s:text(t.anchor.quote))
  endif

  let states = s:request_states(t, a:revision)
  for msg in t.messages
    call add(lines, '')
    call add(lines, 'Message ' . s:quoted(msg.id) . ' by ' . s:author(msg.author, get(msg, 'agent', 0))
          \ . ' at ' . s:text(msg.created_at))
    if get(msg, 'deleted', 0)
      call add(lines, '  [withdrawn]')
      continue
    endif
    if has_key(msg, 'edited_at')
      call add(lines, 'Edited by ' . s:quoted(msg.edited_by) . ' at ' . s:text(msg.edited_at))
    elseif has_key(msg, 'request')
      call add(lines, 'Request to ' . s:quoted(msg.request.to) . ' (' . states[msg.id] . ')')
      call s:reviewed(lines, msg.request)
    elseif has_key(msg, 'response')
      let reply = msg.response
      call add(lines, 'Outcome: ' . s:text(reply.outcome) . ' for request '
            \ . s:quoted(reply.request_id) . ' (' . states[reply.request_id] . ')')
    endif
    if has_key(msg, 'answer')
      call s:answer(lines, msg.answer, t.answer_selection)
    endif
    for part in split(msg.body, "\n", 1)
      call add(lines, '  ' . s:text(part))
    endfor
  endfor
  return lines
endfunction

function! s:render(ctx) abort
  let ctx = a:ctx
  let lines = ['File: ' . s:text(ctx.path), 'Review: ' . s:text(ctx.document_id),
        \ 'Current revision: ' . ctx.revision]
  if has_key(ctx, 'thread')
    call add(lines, 'Enter return  r reply  :DoctThreads list  q close')
    call add(lines, 'Draft: :DoctSend to send or :DoctCancel to discard')
    call extend(lines, s:detail(ctx.thread, ctx.revision))
    let row = 1
  else
    call add(lines, 'j/k select  Enter inspect  q close')
    let row = len(lines) + 1
    for t in ctx.threads
      let preview = strcharpart(t.original_quote, 0, 48)
      call add(lines, s:text(t.id) . '  ' . t.status . '  ' . s:placement(t)
            \ . '  ' . s:thread_author(t) . ': ' . s:text(preview))
    endfor
    if empty(ctx.threads)
      call add(lines, 'No visible threads')
    endif
    let ctx.first = row
  endif

  if !has_key(ctx, 'view')
    noautocmd keepalt botright new
    setlocal buftype=nofile bufhidden=wipe nobuflisted noswapfile noundofile
    setlocal nomodeline undolevels=-1 foldmethod=manual nofoldenable nospell
    setlocal wrap nonumber norelativenumber noscrollbind nocursorbind
    let ctx.view = win_getid()
    nnoremap <silent><buffer> <CR> :<C-U>call doct#command('enter')<CR>
    nnoremap <silent><buffer> r :<C-U>DoctReply<CR>
    nnoremap <silent><buffer> q :<C-U>close<CR>
  endif
  setlocal modifiable
  try
    call setline(1, lines)
    if line('$') > len(lines)
      call deletebufline(bufnr('%'), len(lines) + 1, '$')
    endif
    let b:doct_view = ctx
    call cursor(row, 1)
  finally
    setlocal nomodifiable nomodified
  endtry
endfunction

function! doct#check_view(ctx) abort
  if win_id2win(a:ctx.view) == 0 || getbufvar(winbufnr(a:ctx.view), 'doct_view', {}) isnot a:ctx
    throw 'Discussion view closed or changed; inspect the thread again'
  endif
endfunction

function! doct#sent(ctx, thread) abort
  call doct#check_view(a:ctx)
  noautocmd let focused = win_gotoid(a:ctx.view)
  if !focused
    throw 'Cannot focus the discussion view'
  endif
  let ctx = copy(a:ctx)
  let ctx.thread = a:thread
  call s:render(ctx)
endfunction

function! s:read(ctx) abort
  " A fresh source() has already checked the buffer against the saved file.
  if has_key(a:ctx, 'view')
    call doct#bridge#check(a:ctx)
  endif
  let data = doct#bridge#run(a:ctx, ['threads', a:ctx.path, '--json'])
  call doct#bridge#check(a:ctx)
  if has_key(a:ctx, 'view')
    call doct#check_view(a:ctx)
  endif
  if win_getid() != get(a:ctx, 'view', a:ctx.win)
    throw 'Window changed; inspect the thread again'
  endif
  if data.path !=# a:ctx.path || data.revision !=# a:ctx.revision
    throw 'Source changed; inspect the saved file again'
  endif
  if empty(data.document_id)
    throw 'no initialized adjacent review'
  endif
  if data.document_id !=# get(a:ctx, 'document_id', data.document_id)
    throw 'Review changed; reopen from the source file'
  endif
  return data
endfunction

function! s:find(threads, id) abort
  for thread in a:threads
    if thread.id ==# a:id
      return thread
    endif
  endfor
  throw 'Thread missing or hidden; inspect :DoctThreads again'
endfunction

function! s:open(id) abort
  let origin = exists('b:doct_view') ? b:doct_view : doct#bridge#source()
  let data = s:read(origin)
  let ctx = copy(origin)
  let ctx.document_id = data.document_id
  if has_key(ctx, 'threads')
    unlet ctx.threads ctx.first
  elseif has_key(ctx, 'thread')
    unlet ctx.thread
  endif
  if empty(a:id)
    let ctx.threads = data.threads
  else
    let ctx.thread = s:find(data.threads, a:id)
  endif
  call s:render(ctx)
endfunction

function! s:return(ctx) abort
  let data = s:read(a:ctx)
  let t = s:find(data.threads, a:ctx.thread.id)
  if t.controls[0].guard !=# a:ctx.thread.controls[0].guard || t.location !=# a:ctx.thread.location
    throw 'Thread changed; inspect it again before returning'
  endif
  if t.location.state !=# 'attached'
    throw 'Cannot return: ' . s:placement(t)
  endif
  let pos = doct#bridge#position(a:ctx, t.location.start)
  noautocmd call win_gotoid(a:ctx.win)
  let saved = winsaveview()
  if cursor(pos[0], pos[1]) != 0 || line('.') != pos[0] || col('.') != pos[1]
    call winrestview(saved)
    noautocmd call win_gotoid(a:ctx.view)
    throw 'Vim cannot represent this source position exactly'
  endif
  normal! zv
  noautocmd call win_gotoid(a:ctx.view)
  noautocmd close
  noautocmd call win_gotoid(a:ctx.win)
endfunction

function! doct#command(action, ...) abort
  try
    if a:action ==# 'threads' || a:action ==# 'thread'
      call s:open(a:0 ? a:1 : '')
    elseif a:action ==# 'send'
      call doct#draft#send()
    elseif a:action ==# 'cancel'
      call doct#draft#cancel()
    elseif !exists('b:doct_view')
      throw 'Inspect a discussion with :DoctThreads or :DoctThread ID first'
    elseif a:action ==# 'enter' && has_key(b:doct_view, 'threads')
      let index = line('.') - b:doct_view.first
      if index < 0 || index >= len(b:doct_view.threads)
        throw 'Select a thread row with j/k and press Enter'
      endif
      call s:open(b:doct_view.threads[index].id)
    elseif !has_key(b:doct_view, 'thread')
      throw 'Press Enter on a thread to inspect it first'
    elseif a:action ==# 'reply'
      if b:doct_view.thread.status !=# 'open'
        throw 'Cannot reply to a resolved thread'
      endif
      call doct#bridge#check(b:doct_view)
      call doct#draft#open(b:doct_view)
    else
      call s:return(b:doct_view)
    endif
  catch /^Vim\%((\a\+)\)\=:E36:/
    echohl ErrorMsg
    echomsg 'doct: Not enough room for a review split'
    echohl None
  catch /^\%(Vim\%((\a\+)\)\=:\)\@!/
    echohl ErrorMsg
    echomsg 'doct: ' . s:text(v:exception)
    echohl None
  endtry
endfunction
