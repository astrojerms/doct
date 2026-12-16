if exists('g:loaded_doct') || &compatible
  finish
endif
let g:loaded_doct = 1

command! -nargs=0 DoctThreads call doct#command('threads')
command! -nargs=1 DoctThread  call doct#command('thread', <q-args>)
command! -nargs=0 DoctReply   call doct#command('reply')
command! -nargs=0 DoctSend    call doct#command('send')
command! -nargs=0 DoctCancel  call doct#command('cancel')
command! -nargs=0 DoctReturn  call doct#command('return')
