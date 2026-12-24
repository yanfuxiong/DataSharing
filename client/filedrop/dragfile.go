package filedrop

import (
	"log"
	"path/filepath"
	rtkBusyStatus "rtk-cross-share/client/busyStatus"
	rtkCommon "rtk-cross-share/client/common"
	rtkGlobal "rtk-cross-share/client/global"
	rtkPlatform "rtk-cross-share/client/platform"
	rtkUtils "rtk-cross-share/client/utils"
	rtkMisc "rtk-cross-share/misc"
)

func init() {
	rtkPlatform.SetGoDragFileListRequestCallback(UpdateDragFileListFromLocal)
}

func UpdateDragFileReqDataFromLocal(id string) rtkMisc.CrossShareErr {
	fileCnt := len(dragFileInfoList)
	folderCnt := len(dragFolderList)
	if fileCnt == 0 && folderCnt == 0 {
		log.Printf("[%s] get Drag File info is null", rtkMisc.GetFuncInfo())
		return rtkMisc.ERR_BIZ_DF_DATA_EMPTY
	}

	if dragFileTimeStamp == 0 {
		log.Printf("[%s] get Drag File timestamp is 0", rtkMisc.GetFuncInfo())
		return rtkMisc.ERR_BIZ_DF_INVALID_TIMESTAMP
	}

	if fileCnt > 0 && !rtkMisc.FileExists(dragFileInfoList[0].FilePath) {
		log.Printf("[%s] get File:[%s] info error", rtkMisc.GetFuncInfo(), dragFileInfoList[0].FilePath)
		return rtkMisc.ERR_BIZ_DF_FILE_NOT_EXISTS
	}

	nCacheCount := GetFilesTransferDataSendCacheCount(id)
	if nCacheCount >= rtkGlobal.SendFilesRequestMaxQueueSize {
		log.Printf("[%s] ID[%s] this user file drop cache count:[%d] is too large and over range !", rtkMisc.GetFuncInfo(), id, nCacheCount)
		return rtkMisc.ERR_BIZ_DF_CACHE_OVER_RANGE
	}

	nMsgLength := int(rtkGlobal.P2PMsgMagicLength) //p2p null msg length
	for _, file := range dragFileInfoList {
		nMsgLength = nMsgLength + len(file.FileName) + rtkGlobal.FileInfoMagicLength
	}

	for _, folder := range dragFolderList {
		nMsgLength = nMsgLength + len(folder) + rtkGlobal.StringArrayMagicLength
	}

	if nMsgLength >= rtkGlobal.P2PMsgMaxLength && !rtkUtils.GetClientIsSupportConcurrentTrans(id) {
		log.Printf("[%s] file count:[%d] folder count:[%d], the p2p message is too long and over range!", rtkMisc.GetFuncInfo(), len(dragFileInfoList), len(dragFolderList))
		return rtkMisc.ERR_BIZ_FD_FILE_OVER_RANGE
	}

	updateDragFileReqData(id)

	clientListMap := rtkUtils.GetClientMap()
	ipAddr := string("")
	for _, clientInfo := range clientListMap {
		if clientInfo.ID == id {
			ipAddr = clientInfo.IpAddr
		}
		fileDropReqIdChan <- id
	}

	if ipAddr == "" {
		log.Printf("[%s] ID:[%s] Not found client map data\n\n", rtkMisc.GetFuncInfo(), id)
		return rtkMisc.ERR_BIZ_GET_CLIENT_INFO_EMPTY
	}

	firstFileSize := uint64(0)
	var firstFileName string
	if fileCnt > 0 {
		firstFileSize = uint64(dragFileInfoList[0].FileSize_.SizeHigh)<<32 | uint64(dragFileInfoList[0].FileSize_.SizeLow)
		firstFileName = dragFileInfoList[0].FileName
	} else {
		firstFileName = dragFolderList[0]
	}

	rtkPlatform.GoFileListSendNotify(ipAddr, id, uint32(fileCnt), dragTotalSize, dragFileTimeStamp, firstFileName, firstFileSize, getFileDropDataDetails(id, ipAddr))
	rtkBusyStatus.SetBusyStatus()
	return rtkMisc.SUCCESS
}

func UpdateDragFileReqDataFromDst(id string) {
	updateDragFileReqData(id)
}

func updateDragFileReqData(id string) {
	targetData := FileDropData{
		SrcFileList:   dragFileInfoList,
		ActionType:    rtkCommon.P2PFileActionType_Drag,
		TimeStamp:     dragFileTimeStamp,
		FolderList:    dragFolderList,
		SrcRootPath:   dragSrcRootPath,
		TotalDescribe: dragTotalDesc,
		TotalSize:     dragTotalSize,
		DstFilePath:   "",
		Cmd:           rtkCommon.FILE_DROP_REQUEST,
		DstFileList:   dragDstFileList,
	}

	fileDropDataMutex.Lock()
	fileDropDataMap[id] = targetData
	fileDropDataMutex.Unlock()
}

func updateDragFileRespData(id string) {
	fileDropDataMutex.Lock()
	defer fileDropDataMutex.Unlock()
	if fileDragData, ok := fileDropDataMap[id]; ok {
		if fileDragData.ActionType != rtkCommon.P2PFileActionType_Drag {
			log.Printf("[%s] Err: Update file drag failed. Invalid ActionType: %s", rtkMisc.GetFuncInfo(), fileDragData.ActionType)
			return
		}
		if fileDragData.Cmd == rtkCommon.FILE_DROP_REQUEST {
			fileDragData.Cmd = rtkCommon.FILE_DROP_ACCEPT
			fileDragData.DstFilePath = rtkPlatform.GetDownloadPath()
			fileDropDataMap[id] = fileDragData
		} else {
			log.Printf("[%s] Err: Update file drag failed. Invalid cmd: %s", rtkMisc.GetFuncInfo(), fileDragData.Cmd)
		}
	}
}

func UpdateDragFileRespDataFromDst(id string) {
	updateDragFileRespData(id)

	nCount := rtkUtils.GetClientCount()
	for i := 0; i < nCount; i++ {
		fileDropRespIdChan <- id
	}
}

func UpdateDragFileRespDataFromLocal(id string, cmd rtkCommon.FileDropCmd, filePath string) {
	updateDragFileRespData(id)
}

func updateDragFileList(fileInfoList []rtkCommon.FileInfo, folderList []string, total, timeStamp uint64, totalDesc, srcRootPath string, dstFileList []rtkCommon.FileInfoEx) {
	fileDropDataMutex.Lock()
	defer fileDropDataMutex.Unlock()

	dragFileInfoList = fileInfoList
	dragFileTimeStamp = timeStamp
	dragFolderList = folderList
	dragTotalDesc = totalDesc
	dragSrcRootPath = srcRootPath
	dragTotalSize = total
	dragDstFileList = dstFileList
}

func UpdateDragFileListFromLocal(fileInfoList []rtkCommon.FileInfo, folderList []string, total, timeStamp uint64, totalDesc, srcRootPath string) {
	updateDragFileList(fileInfoList, folderList, total, timeStamp, totalDesc, srcRootPath, nil)
}

func UpdateDragFileListFromDst(fileInfoList []rtkCommon.FileInfo, folderList []string, total, timeStamp uint64, totalDesc string, dstFileList []rtkCommon.FileInfoEx) {
	updateDragFileList(fileInfoList, folderList, total, timeStamp, totalDesc, "", dstFileList)
}

// ********************  Setup Dst file info ****************

func SetupDstDragFileList(id, ip string, fileList []rtkCommon.FileInfo, folderList []string, totalSize, timeStamp uint64, totalDesc string) {
	if len(folderList) > 0 {
		fileList, folderList = GetTargetFileList(id, rtkPlatform.GetDownloadPath(), fileList, folderList)
	}
	var firstFileSize uint64
	var firstFileName string
	dstFileList := make([]rtkCommon.FileInfoEx, 0)
	for i, fileInfo := range fileList {
		fileSize := uint64(fileInfo.FileSize_.SizeHigh)<<32 | uint64(fileInfo.FileSize_.SizeLow)
		fileName := rtkMisc.AdaptationPath(fileInfo.FileName)
		dstFilePath, dstfileName := GetTargetDstPathName(id, filepath.Join(rtkPlatform.GetDownloadPath(), fileName), fileName)

		dstFileList = append(dstFileList, rtkCommon.FileInfoEx{
			FileSize: fileSize,
			FilePath: dstFilePath,
			FileName: dstfileName,
		})

		if i == 0 {
			firstFileSize = fileSize
			firstFileName = dstfileName
		}
	}

	UpdateDragFileListFromDst(fileList, folderList, totalSize, timeStamp, totalDesc, dstFileList)
	UpdateDragFileReqDataFromDst(id)

	nFileCount := uint32(len(fileList))
	if nFileCount == 0 {
		firstFileName = filepath.Join(rtkMisc.AdaptationPath(folderList[0]))
		firstFileSize = 0
	}

	UpdateDragFileRespDataFromDst(id)
	rtkPlatform.GoFileListReceiveNotify(ip, id, nFileCount, totalSize, timeStamp, firstFileName, firstFileSize, getFileDropDataDetails(id, ip))
	rtkBusyStatus.SetBusyStatus()
}
