package filedrop

import (
	"context"
	"encoding/json"
	"log"
	"path/filepath"
	rtkBusyStatus "rtk-cross-share/client/busyStatus"
	rtkCommon "rtk-cross-share/client/common"
	rtkPlatform "rtk-cross-share/client/platform"
	rtkUtils "rtk-cross-share/client/utils"
	rtkMisc "rtk-cross-share/misc"
)

func updateFileListDrop(id string, srcFileList []rtkCommon.FileInfo, folderList []string, total, timeStamp uint64, totalDesc, srcRootPath string, dstFileList []rtkCommon.FileInfoEx) {
	fileDropDataMutex.Lock()
	defer fileDropDataMutex.Unlock()

	fileDropDataMap[id] = FileDropData{
		SrcFileList:   srcFileList,
		ActionType:    rtkCommon.P2PFileActionType_Drop,
		TimeStamp:     timeStamp,
		FolderList:    folderList,
		SrcRootPath:   srcRootPath,
		TotalDescribe: totalDesc,
		TotalSize:     total,

		DstFilePath: "",
		Cmd:         rtkCommon.FILE_DROP_REQUEST,
		DstFileList: dstFileList,
	}

}

func UpdateFileListDropReqDataFromLocal(id string, fileInfoList []rtkCommon.FileInfo, folderList []string, total, timeStamp uint64, totalDesc, srcRootPath string) {
	updateFileListDrop(id, fileInfoList, folderList, total, timeStamp, totalDesc, srcRootPath, nil)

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
		return
	}

	firstFileSize := uint64(0)
	var firstFileName string
	if len(fileInfoList) > 0 {
		firstFileSize = uint64(fileInfoList[0].FileSize_.SizeHigh)<<32 | uint64(fileInfoList[0].FileSize_.SizeLow)
		firstFileName = fileInfoList[0].FileName
	} else {
		firstFileName = folderList[0]
	}

	rtkPlatform.GoFileListSendNotify(ipAddr, id, uint32(len(fileInfoList)), total, timeStamp, firstFileName, firstFileSize, getFileDropDataDetails(id, ipAddr))
	rtkBusyStatus.SetBusyStatus()
}

func UpdateFileListDropReqDataFromDst(id string, fileInfoList []rtkCommon.FileInfo, folderList []string, total, timeStamp uint64, totalDesc string, dstFileList []rtkCommon.FileInfoEx) {
	updateFileListDrop(id, fileInfoList, folderList, total, timeStamp, totalDesc, "", dstFileList)
}

func UpdateFileDropRespDataFromLocal(id string, cmd rtkCommon.FileDropCmd, filePath string) {
	updateFileDropRespData(id, cmd, filePath)

	nCount := rtkUtils.GetClientCount()
	for i := 0; i < nCount; i++ {
		fileDropRespIdChan <- id
	}
}

func UpdateFileDropRespDataFromDst(id string, cmd rtkCommon.FileDropCmd, filePath string) {
	updateFileDropRespData(id, cmd, filePath)

	nCount := rtkUtils.GetClientCount()
	for i := 0; i < nCount; i++ {
		fileDropRespIdChan <- id
	}
}

func updateFileDropRespData(id string, cmd rtkCommon.FileDropCmd, filePath string) {
	fileDropDataMutex.Lock()
	if fileDropData, ok := fileDropDataMap[id]; ok {
		if fileDropData.ActionType != rtkCommon.P2PFileActionType_Drop {
			log.Printf("[%s] Err: Update file drop failed. Invalid ActionType: %s", rtkMisc.GetFuncInfo(), fileDropData.ActionType)
			return
		}

		if fileDropData.Cmd == rtkCommon.FILE_DROP_REQUEST {
			if cmd == rtkCommon.FILE_DROP_ACCEPT {
				if rtkMisc.FolderExists(filePath) {
					fileDropData.DstFilePath = filePath
				} else {
					fileDropData.DstFilePath = filepath.Dir(filePath)
					fileDropData.SrcFileList[0].FileName = filepath.Base(filePath)
				}
			}

			fileDropData.Cmd = cmd
			fileDropDataMap[id] = fileDropData
		} else {
			log.Printf("[%s] Err: Update file drop failed. Invalid state:%s", rtkMisc.GetFuncInfo(), fileDropData.Cmd)
		}
	}
	fileDropDataMutex.Unlock()
}

func GetFileDropData(id string) (FileDropData, bool) {
	fileDropDataMutex.RLock()
	fileDropData, ok := fileDropDataMap[id]
	fileDropDataMutex.RUnlock()
	return fileDropData, ok
}

func GetFileDropDataLen(id string) int {
	fileDropDataMutex.RLock()
	fileDropData, ok := fileDropDataMap[id]
	fileDropDataMutex.RUnlock()
	if ok {
		encodedData, err := json.Marshal(fileDropData)
		if err != nil {
			log.Printf("[%s] Failed to Marshal fileDropData data, err: %+v", rtkMisc.GetFuncInfo(), err)
		} else {
			return len(encodedData)
		}
	} else {
		log.Printf("[%s], ID[%s] Not fount file data", rtkMisc.GetFuncInfo(), id)
	}
	return 0
}

func GetFileDropDataDetailsData(id string) []byte {
	fileDropDataMutex.RLock()
	fileDropData, ok := fileDropDataMap[id]
	fileDropDataMutex.RUnlock()
	if ok {
		encodedData, err := json.Marshal(fileDropData)
		if err != nil {
			log.Printf("[%s] Failed to Marshal fileDropData data, err: %+v", rtkMisc.GetFuncInfo(), err)
		} else {
			return encodedData
		}
	} else {
		log.Printf("[%s], ID[%s] Not fount file data", rtkMisc.GetFuncInfo(), id)
	}
	return nil
}

func getFileDropDataDetails(id, ipAddr string) string {
	fileDropDataMutex.RLock()
	fileDropData, ok := fileDropDataMap[id]
	fileDropDataMutex.RUnlock()

	if !ok {
		log.Printf("[%s], ID[%s] Not fount file data", rtkMisc.GetFuncInfo(), id)
		return ""
	}

	notifyInfo := FileDataTransDetails{
		ID:            id,
		IPAddr:        ipAddr,
		TimeStamp:     fileDropData.TimeStamp,
		FileList:      make([]rtkCommon.FileInfoEx, 0),
		TotalSize:     fileDropData.TotalSize,
		TotalDescribe: fileDropData.TotalDescribe,
	}

	if fileDropData.Cmd == rtkCommon.FILE_DROP_ACCEPT && fileDropData.DstFilePath != "" { // DST
		notifyInfo.FolderList = make([]string, 0)
		for _, folder := range fileDropData.FolderList {
			notifyInfo.FolderList = append(notifyInfo.FolderList, rtkMisc.AdaptationPath(folder))
		}
		notifyInfo.RootPath = fileDropData.DstFilePath

		for i, fileItem := range fileDropData.DstFileList {
			if i == 0 {
				notifyInfo.FirstFileSize = fileItem.FileSize
				notifyInfo.FirstFileName = fileItem.FileName
			}
			notifyInfo.FileList = append(notifyInfo.FileList, fileItem)
		}
	} else { // SRC
		var fileInfo rtkCommon.FileInfoEx
		for i, fileItem := range fileDropData.SrcFileList {
			fileInfo.FileSize = uint64(fileItem.FileSize_.SizeHigh)<<32 | uint64(fileItem.FileSize_.SizeLow)
			fileInfo.FileName = fileItem.FileName
			fileInfo.FilePath = fileItem.FilePath
			if i == 0 {
				notifyInfo.FirstFileSize = fileInfo.FileSize
				notifyInfo.FirstFileName = fileInfo.FileName
			}
			notifyInfo.FileList = append(notifyInfo.FileList, fileInfo)
		}
		notifyInfo.FolderList = fileDropData.FolderList
		notifyInfo.RootPath = fileDropData.SrcRootPath
	}

	encodedData, err := json.Marshal(notifyInfo)
	if err != nil {
		log.Printf("[%s] Failed to Marshal FileDataTransDetails data, err: %+v", rtkMisc.GetFuncInfo(), err)
		return ""
	}

	return string(encodedData)
}

func ResetFileDropData(id string) {
	fileDropDataMutex.Lock()
	delete(fileDropDataMap, id)
	fileDropDataMutex.Unlock()

	dragFileInfoList = nil
	dragFolderList = nil
	dragFileTimeStamp = 0
	dragTotalSize = 0
	dragTotalDesc = ""
}

func ClearFileDropData(id string, timestamp uint64) {
	if fileDropData, ok := fileDropDataMap[id]; ok {
		if fileDropData.TimeStamp == timestamp {
			delete(fileDropDataMap, id)
		}
	}

	if dragFileTimeStamp == timestamp {
		dragFileInfoList = nil
		dragFolderList = nil
		dragFileTimeStamp = 0
		dragTotalSize = 0
		dragTotalDesc = ""
		dragDstFileList = nil
	}
}

func init() {
	dragFileInfoList = nil
	dragFolderList = nil
	dragFileTimeStamp = 0
	dragTotalSize = 0
	dragTotalDesc = ""
	dragDstFileList = nil

	rtkPlatform.SetGoFileDropResponseCallback(UpdateFileDropRespDataFromLocal) //pop-up confirmation
	rtkPlatform.SetGoFileListDropRequestCallback(UpdateFileListDropReqDataFromLocal)

}

func WatchFileDropReqEvent(ctx context.Context, id string, resultChan chan<- string) {
	for {
		select {
		case <-ctx.Done():
			close(resultChan)
			return
		case triggerId := <-fileDropReqIdChan:
			if triggerId == id {
				resultChan <- id
			}
		}
	}
}

func WatchFileDropRespEvent(ctx context.Context, id string, resultChan chan<- string) {
	for {
		select {
		case <-ctx.Done():
			close(resultChan)
			return
		case triggerId := <-fileDropRespIdChan:
			if triggerId == id {
				resultChan <- id
			}
		}
	}
}

// ********************  Setup Dst file info ****************

func SetupDstFileListDrop(id, ip, totalDesc string, fileList []rtkCommon.FileInfo, folderList []string, totalSize, timestamp uint64) {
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
	UpdateFileListDropReqDataFromDst(id, fileList, folderList, totalSize, timestamp, totalDesc, dstFileList)

	if rtkPlatform.GetConfirmDocumentsAccept() { // need pop-up confirmation,
		rtkPlatform.GoSetupFileListDrop(ip, id, "", totalDesc, uint32(len(fileList)), uint32(len(folderList)), timestamp)
	} else { //No need to confirm
		nFileCount := uint32(len(fileList))
		if nFileCount == 0 {
			firstFileName = filepath.Join(rtkMisc.AdaptationPath(folderList[0]))
			firstFileSize = 0
		}

		UpdateFileDropRespDataFromDst(id, rtkCommon.FILE_DROP_ACCEPT, rtkPlatform.GetDownloadPath())
		rtkPlatform.GoFileListReceiveNotify(ip, id, nFileCount, totalSize, timestamp, firstFileName, firstFileSize, getFileDropDataDetails(id, ip))
	}
	rtkBusyStatus.SetBusyStatus()
}

func SetupDstFileDropDataDetails(id, ipAddr string, details []byte) rtkMisc.CrossShareErr {
	var fileDataDetails FileDropData
	err := json.Unmarshal(details, &fileDataDetails)
	if err != nil {
		log.Printf("[%s] Unmarshal details[%s] err:%+v", rtkMisc.GetFuncInfo(), string(details), err)
		return rtkMisc.ERR_BIZ_JSON_UNMARSHAL
	}

	if len(fileDataDetails.SrcFileList) == 0 && len(fileDataDetails.FolderList) == 0 {
		log.Printf("[%s] ID[%s] IP:[%s] get file drop data is null", rtkMisc.GetFuncInfo(), id, ipAddr)
		return rtkMisc.ERR_BIZ_FD_DATA_INVALID
	}

	if len(fileDataDetails.FolderList) > 0 {
		fileDataDetails.SrcFileList, fileDataDetails.FolderList = GetTargetFileList(id, rtkPlatform.GetDownloadPath(), fileDataDetails.SrcFileList, fileDataDetails.FolderList)
	}

	var firstFileSize uint64
	var firstFileName string
	dstFileList := make([]rtkCommon.FileInfoEx, 0)
	for i, fileInfo := range fileDataDetails.SrcFileList {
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

	if rtkPlatform.GetConfirmDocumentsAccept() { // need pop-up confirmation
		log.Printf("nedd pop-up confirmation, this case not yet achieved!")
	} else {
		UpdateFileListDropReqDataFromDst(id, fileDataDetails.SrcFileList, fileDataDetails.FolderList, fileDataDetails.TotalSize, fileDataDetails.TimeStamp, fileDataDetails.TotalDescribe, dstFileList)

		nFileCount := uint32(len(dstFileList))
		if nFileCount == 0 {
			firstFileName = filepath.Join(rtkMisc.AdaptationPath(fileDataDetails.FolderList[0]))
			firstFileSize = 0
		}
		UpdateFileDropRespDataFromDst(id, rtkCommon.FILE_DROP_ACCEPT, rtkPlatform.GetDownloadPath())
		rtkPlatform.GoFileListReceiveNotify(ipAddr, id, nFileCount, fileDataDetails.TotalSize, fileDataDetails.TimeStamp, firstFileName, firstFileSize, getFileDropDataDetails(id, ipAddr))
	}
	rtkBusyStatus.SetBusyStatus()
	return rtkMisc.SUCCESS
}
